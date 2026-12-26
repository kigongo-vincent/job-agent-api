package jobs

import (
	"context"
	"log/slog"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/models"
)

// FindForm follows a new application's link past job boards' adverts, then
// takes the application further.
type FindForm struct {
	ApplicationID string
	Score         int
}

func (FindForm) JobName() string { return "applications.find-form" }

func (j FindForm) UniqueID() string { return j.ApplicationID }

func (FindForm) JobOptions() queue.Options {
	return queue.Options{Tries: 1, UniqueFor: 10 * time.Minute, Timeout: 2 * time.Minute}
}

func (j FindForm) Handle(ctx context.Context) error {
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
	if application.Stage == "draft" && actions.FormAddress(&application) != "" {
		if _, _, err := actions.FindForm(ctx, &user, &application); err != nil {
			slog.WarnContext(ctx, "The employer's form wasn't looked up.", "application", application.ID, "error", err)
		}
		// It may have a new address, or be an email now.
		if application, err = model.Query[models.Application]().WhereEq("id", j.ApplicationID).First(ctx); err != nil {
			if db.IsNotFound(err) {
				return nil
			}
			return err
		}
	}
	if application.Stage != "draft" || application.UpdatedBy != "system" {
		return nil
	}

	return prepare(ctx, &user, &application, j.Score)
}
