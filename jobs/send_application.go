package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/models"
	"app/services"
	"app/support/google"
)

// SendApplication emails a submitted application from the applicant's Gmail,
// with the documents the draft picked attached.
type SendApplication struct {
	ApplicationID string
}

func (SendApplication) JobName() string { return "applications.send" }

func (SendApplication) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{time.Minute, 5 * time.Minute}, Timeout: 2 * time.Minute}
}

func (j SendApplication) Handle(ctx context.Context) error {
	application, err := model.Query[models.Application]().WhereEq("id", j.ApplicationID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	// Moved back to drafts during the undo window, or already delivered.
	if application.Stage != "submitted" || application.GmailMessageID != nil || application.Draft == nil {
		return nil
	}
	draft := application.Draft.V
	if draft.To == nil || *draft.To == "" {
		return queue.Fail(errors.New("the job has no email address to apply to"))
	}

	user, err := model.Query[models.User]().WhereEq("id", application.UserID).First(ctx)
	if err != nil {
		return err
	}
	if application.UpdatedBy == "system" {
		w, err := actions.WorkspaceOf(ctx, &user)
		if err != nil {
			return err
		}
		// Paused or switched to review since it was queued: hold it. The agent
		// picks it up again if the user lets it send.
		if s := w.SettingsOr(); actions.IsPaused(ctx, s) || !actions.SendsAlone(s) {
			return model.Update(ctx, &application, db.Values{"stage": "draft", "detail": nil, "needs": "Ready to send", "submitted_at": nil, "send_at": nil})
		}
	}
	task := actions.StartActivity(ctx, user.ID, models.ActivitySend, "Sending your application to "+application.Company, "Getting your documents ready").For(application.ID)
	attachments, err := attachmentsFor(ctx, user, draft)
	if err != nil {
		task.Fail("Couldn't read one of your documents")
		return err
	}

	task.Step(fmt.Sprintf("Sending from your Gmail to %s with %s", *draft.To, attachmentCount(len(attachments))))
	sent, err := google.SendMail(ctx, &user, google.Mail{
		To:          *draft.To,
		Subject:     deref(draft.Subject),
		Text:        deref(draft.Message),
		Attachments: attachments,
	})
	if errors.Is(err, google.ErrNotConnected) || errors.Is(err, google.ErrReconnect) {
		task.Fail("Gmail isn't connected; reconnect it in Settings")
		return queue.Fail(err)
	}
	if err != nil {
		task.Fail("Gmail didn't take it; trying again shortly")
		return err
	}
	err = model.Update(ctx, &application, db.Values{
		"detail":           "Sent from Gmail",
		"sent_to":          *draft.To,
		"gmail_message_id": sent.ID,
		"gmail_thread_id":  sent.ThreadID,
		"send_at":          nil,
	})
	if err != nil {
		task.Fail("Sent, but couldn't record it")
		return err
	}
	task.Done("Delivered to " + *draft.To)

	return nil
}

// Failed puts the application back in drafts so the user can send it again.
func (j SendApplication) Failed(ctx context.Context, err error) error {
	reason := "Gmail didn't send it. Try again."
	if errors.Is(err, google.ErrNotConnected) || errors.Is(err, google.ErrReconnect) {
		reason = "Not sent: reconnect Gmail in Settings, then send again."
	}
	_, updateErr := db.Table("applications").
		WhereEq("id", j.ApplicationID).
		WhereNull("gmail_message_id").
		Update(ctx, db.Values{"stage": "draft", "detail": reason, "submitted_at": nil, "send_at": nil})

	return updateErr
}

func attachmentsFor(ctx context.Context, user models.User, draft models.Draft) ([]google.Attachment, error) {
	var ids []string
	for _, doc := range draft.Documents {
		if doc.DocID != nil {
			ids = append(ids, *doc.DocID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	docs, err := model.Query[models.Document]().WhereEq("user_id", user.ID).WhereIn("id", ids).Get(ctx)
	if err != nil {
		return nil, err
	}
	files := services.From(ctx).Files
	attachments := make([]google.Attachment, 0, len(docs))
	for _, doc := range docs {
		data, err := files.Get(ctx, doc.Path)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", doc.FileName, err)
		}
		attachments = append(attachments, google.Attachment{Name: doc.FileName, Mime: doc.Mime, Data: data})
	}

	return attachments, nil
}

func attachmentCount(n int) string {
	switch n {
	case 0:
		return "no attachments"
	case 1:
		return "1 attachment"
	}
	return fmt.Sprintf("%d attachments", n)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
