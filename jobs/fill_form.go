package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/models"
	"app/services"
	"app/support/formfill"
)

// FillForm works through an employer's own web form in a browser. Without
// Send it only reads the questions and prepares the answers.
type FillForm struct {
	ApplicationID string
	Send          bool
	// Alone means the agent started it. It sends only if the user's settings
	// allow, checked again right before sending.
	Alone bool
	// Follow lets a form that turns out ready be sent straight after reading.
	Follow bool
}

func (FillForm) JobName() string { return "applications.fill-form" }

func (j FillForm) UniqueID() string { return fmt.Sprint(j.ApplicationID, j.Send) }

// One try: a second could apply twice.
func (FillForm) JobOptions() queue.Options {
	return queue.Options{Tries: 1, UniqueFor: 15 * time.Minute, Timeout: 8 * time.Minute}
}

func (j FillForm) Handle(ctx context.Context) error {
	application, err := model.Query[models.Application]().WhereEq("id", j.ApplicationID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	user, err := model.Query[models.User]().WhereEq("id", application.UserID).WhereNull("suspended_at").First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if j.Send {
		// The letter may go into the form, so it's there before the form opens.
		if err := actions.EnsureCoverLetter(ctx, &user, &application); err != nil && !errors.Is(err, actions.ErrNoDraft) {
			slog.WarnContext(ctx, "The formal cover letter wasn't attached.", "application", application.ID, "error", err)
		}
	}

	status := map[bool]string{true: models.FormFilling, false: models.FormReading}[j.Send]
	claimed, err := actions.ChangeForm(ctx, &user, application.ID, func(ctx context.Context, a *models.Application, draft *models.Draft) (db.Values, error) {
		// The handler has already marked it when the user asked.
		if draft.Form.Status != status {
			if err := actions.FormOpen(ctx, a); err != nil {
				return nil, formfill.ErrStop
			}
		}
		if a.Stage != "draft" {
			return nil, formfill.ErrStop
		}
		draft.Form.Status, draft.Form.Reason = status, ""
		return nil, nil
	})
	if errors.Is(err, formfill.ErrStop) {
		return nil
	}
	if err != nil {
		return err
	}
	application = *claimed
	browser := services.From(ctx).Browser
	if browser == nil {
		return j.finish(ctx, &user, &application, formfill.Result{Status: formfill.Blocked, Reason: "Njia can't open web forms right now. Finish it on their site."}, nil)
	}

	kind, title := models.ActivityDraft, "Reading "+application.Company+"'s application form"
	if j.Send {
		kind, title = models.ActivitySend, "Filling in "+application.Company+"'s application form"
	}
	task := actions.StartActivity(ctx, user.ID, kind, title, "Starting a private browser").For(application.ID)

	run := formfill.Run{
		Browser: browser, Send: j.Send, Step: task.Step,
		Answer: func(ctx context.Context, page formfill.Page) ([]formfill.Answer, bool, error) {
			found, err := actions.AnswerForm(ctx, &user, &application, page)
			if err != nil {
				return nil, false, err
			}
			changed, err := actions.ChangeForm(ctx, &user, application.ID, func(_ context.Context, _ *models.Application, draft *models.Draft) (db.Values, error) {
				draft.Form.URL = page.URL
				actions.MergeForm(draft, found)
				return nil, nil
			})
			if err != nil {
				return nil, false, err
			}
			application = *changed
			return found.Answers, found.Ready, nil
		},
		BeforeSending: func(ctx context.Context) error { return j.commit(ctx, &user, application.ID) },
	}
	result, err := run.Do(ctx, actions.FormAddress(&application))
	if errors.Is(err, formfill.ErrStop) {
		task.Done("Stopped: it's waiting for you")
		return j.release(ctx, &user)
	}
	if err != nil && result.Status == "" {
		task.Fail("Something went wrong; nothing was sent")
		return errors.Join(err, j.release(ctx, &user))
	}
	if err != nil {
		slog.WarnContext(ctx, "A web form wasn't finished.", "application", application.ID, "url", result.URL, "error", err)
	}

	return j.finish(ctx, &user, &application, result, task)
}

// commit is the last check before the final click, and records that it's
// happening: whatever goes wrong afterwards, it's never sent twice.
func (j FillForm) commit(ctx context.Context, user *models.User, id string) error {
	_, err := actions.ChangeForm(ctx, user, id, func(ctx context.Context, a *models.Application, draft *models.Draft) (db.Values, error) {
		if a.Stage != "draft" || draft.Form.Status != models.FormFilling {
			return nil, formfill.ErrStop
		}
		if j.Alone {
			// Forms are filled side by side, so take turns counting against the cap.
			if _, err := model.Query[models.Workspace]().WhereEq("user_id", user.ID).LockForUpdate().First(ctx); err != nil {
				return nil, err
			}
			w, err := actions.WorkspaceOf(ctx, user)
			if err != nil {
				return nil, err
			}
			left, err := actions.SendAllowance(ctx, user.ID, w.SettingsOr())
			if err != nil {
				return nil, err
			}
			if left == 0 || !actions.MaySubmitFormAlone(ctx, w.SettingsOr(), a) {
				return nil, formfill.ErrStop
			}
		}
		draft.Form.Status = models.FormSending
		return db.Values{"submitted_at": date.Now(ctx)}, nil
	})

	return err
}

func (j FillForm) finish(ctx context.Context, user *models.User, application *models.Application, result formfill.Result, task *actions.AgentTask) error {
	status := map[formfill.Status]string{
		formfill.Ready: models.FormReady, formfill.NeedsAnswers: models.FormNeedsYou, formfill.Blocked: models.FormBlocked,
		formfill.Failed: models.FormFailed, formfill.Sent: models.FormSent, formfill.Unsure: models.FormUnsure,
	}[result.Status]
	picture, err := actions.KeepPicture(ctx, user, application, result.Picture)
	if err != nil {
		slog.WarnContext(ctx, "The picture of the form wasn't kept.", "application", application.ID, "error", err)
	}

	changed, err := actions.ChangeForm(ctx, user, application.ID, func(ctx context.Context, a *models.Application, draft *models.Draft) (db.Values, error) {
		draft.Form.Status, draft.Form.Reason = status, result.Reason
		if result.URL != "" {
			draft.Form.URL = result.URL
		}
		if picture != nil {
			draft.Form.PictureID = picture
		}
		if status != models.FormSent {
			return db.Values{"submitted_at": nil}, nil
		}
		by := "user"
		if j.Alone {
			by = "system"
		}
		return db.Values{"stage": "submitted", "detail": "Sent through their form", "missing": 0, "needs": nil, "updated_by": by, "submitted_at": date.Now(ctx)}, nil
	})
	if errors.Is(err, formfill.ErrStop) {
		task.Done("The application was removed")
		return nil
	}
	if err != nil {
		task.Fail("Couldn't record how it went")
		return err
	}

	switch status {
	case models.FormSent:
		task.Done(application.Company + " confirmed they have it")
	case models.FormReady, models.FormNeedsYou:
		if changed.Missing > 0 {
			task.Done("Needs you: " + deref(changed.Needs))
			return nil
		}
		task.Done("Every question has an answer")
		return j.follow(ctx, user, changed)
	case models.FormUnsure:
		task.Done("Sent, but they didn't confirm it. Check if it arrived.")
	default:
		task.Fail(result.Reason)
	}

	return nil
}

// follow sends a form the agent has just read, when it may.
func (j FillForm) follow(ctx context.Context, user *models.User, application *models.Application) error {
	if j.Send || !j.Follow {
		return nil
	}
	w, err := actions.WorkspaceOf(ctx, user)
	if err != nil || !actions.MaySubmitFormAlone(ctx, w.SettingsOr(), application) {
		return err
	}
	left, err := actions.SendAllowance(ctx, user.ID, w.SettingsOr())
	if err != nil || left == 0 {
		return err
	}
	_, err = queue.Dispatch(ctx, FillForm{ApplicationID: application.ID, Send: true, Alone: true})

	return err
}

// release hands a form that stopped partway back to the user. One that was
// being sent may have gone, so it's never offered for sending again.
func (j FillForm) release(ctx context.Context, user *models.User) error {
	_, err := actions.ChangeForm(ctx, user, j.ApplicationID, func(_ context.Context, _ *models.Application, draft *models.Draft) (db.Values, error) {
		switch draft.Form.Status {
		case models.FormReading:
			draft.Form.Status, draft.Form.Reason = models.FormFailed, "Reading their form was interrupted. Try again."
		case models.FormFilling:
			draft.Form.Status = models.FormReady
		case models.FormSending:
			draft.Form.Status, draft.Form.Reason = models.FormUnsure, "Sending was interrupted, so it may have gone. Check before you apply again."
			return db.Values{"submitted_at": nil}, nil
		}
		return nil, nil
	})
	if errors.Is(err, formfill.ErrStop) {
		return nil
	}

	return err
}

func (j FillForm) Failed(ctx context.Context, _ error) error {
	application, err := model.Query[models.Application]().WhereEq("id", j.ApplicationID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	user, err := model.Find[models.User](ctx, application.UserID)
	if err != nil {
		return err
	}

	return j.release(ctx, &user)
}
