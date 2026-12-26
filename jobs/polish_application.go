package jobs

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/models"
)

// Continue takes a new application as far as the user's settings allow: its
// link is followed to where it really goes, AI writes it for the job if it's
// set up, then it's emailed, or its web form is opened.
func Continue(ctx context.Context, user *models.User, application *models.Application, score int) error {
	if actions.FormAddress(application) == "" {
		return prepare(ctx, user, application, score)
	}
	_, err := queue.Dispatch(ctx, FindForm{ApplicationID: application.ID, Score: score})

	return err
}

func prepare(ctx context.Context, user *models.User, application *models.Application, score int) error {
	if !actions.CanPolish(ctx, user) {
		return proceed(ctx, user, application, score)
	}
	if err := model.Update(ctx, application, db.Values{"detail": actions.Polishing}); err != nil {
		return err
	}
	_, err := queue.Dispatch(ctx, PolishApplication{ApplicationID: application.ID, Score: score})

	return err
}

func proceed(ctx context.Context, user *models.User, application *models.Application, score int) error {
	if application.Channel == "email" {
		return SubmitIfAllowed(ctx, user, application, score)
	}
	w, err := actions.WorkspaceOf(ctx, user)
	if err != nil {
		return err
	}
	settings := w.SettingsOr()
	if !settings.Autonomy.Channels.Forms || actions.IsPaused(ctx, settings) || actions.FormOpen(ctx, application) != nil {
		return nil
	}
	_, err = queue.Dispatch(ctx, FillForm{
		ApplicationID: application.ID, Alone: true,
		// The user picked this job, so only their own threshold can hold it back.
		Follow: settings.Autonomy.Level != "threshold" || score >= settings.Autonomy.Threshold,
	})

	return err
}

// PolishApplication has AI write an application before it goes further.
type PolishApplication struct {
	ApplicationID string
	Score         int
}

func (PolishApplication) JobName() string { return "applications.polish" }

func (j PolishApplication) UniqueID() string { return j.ApplicationID }

func (PolishApplication) JobOptions() queue.Options {
	return queue.Options{Tries: 1, UniqueFor: 10 * time.Minute, Timeout: 3 * time.Minute}
}

func (j PolishApplication) Handle(ctx context.Context) error {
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

	written := actions.PolishApplication(ctx, &user, &application)
	if err := j.release(ctx); err != nil {
		return errors.Join(written, err)
	}
	// Written or not, the application is complete, so it goes on.
	fresh, err := model.Query[models.Application]().WhereEq("id", j.ApplicationID).First(ctx)
	if err != nil || fresh.Stage != "draft" || fresh.UpdatedBy != "system" {
		if db.IsNotFound(err) {
			err = nil
		}
		return errors.Join(written, err)
	}

	return errors.Join(written, proceed(ctx, &user, &fresh, j.Score))
}

func (j PolishApplication) release(ctx context.Context) error {
	_, err := db.Table("applications").WhereEq("id", j.ApplicationID).WhereEq("detail", actions.Polishing).Update(ctx, db.Values{"detail": nil})

	return err
}

func (j PolishApplication) Failed(ctx context.Context, _ error) error { return j.release(ctx) }
