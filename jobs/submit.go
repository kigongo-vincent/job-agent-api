package jobs

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/models"
)

// Submit marks a finished draft as applied. An email application is queued to
// leave the user's Gmail after the undo window; for any other, the user
// applies on the employer's site. by is who decided: user or system.
func Submit(ctx context.Context, user *models.User, application *models.Application, by string) error {
	w, err := actions.WorkspaceOf(ctx, user)
	if err != nil {
		return err
	}
	byEmail := application.Channel == "email"
	undo := time.Duration(max(w.SettingsOr().UndoMinutes, 0)) * time.Minute

	detail := "Applied on their site"
	var sendAt *time.Time
	if byEmail {
		at := date.Now(ctx).Add(undo)
		sendAt = &at
		detail = "Sending from Gmail now"
		if undo > 0 {
			detail = "Queued to send from Gmail · move it back to drafts to cancel"
		}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, application, db.Values{
			"stage":        "submitted",
			"detail":       detail,
			"missing":      0,
			"needs":        nil,
			"updated_by":   by,
			"submitted_at": date.Now(ctx),
			"send_at":      sendAt,
		}); err != nil {
			return err
		}
		if !byEmail {
			return nil
		}
		_, err := queue.Delay(undo).Dispatch(ctx, SendApplication{ApplicationID: application.ID})

		return err
	})
}

// SubmitIfAllowed sends a job's finished application straight away when the
// user's settings let the agent send without asking.
func SubmitIfAllowed(ctx context.Context, user *models.User, application *models.Application, score int) error {
	w, err := actions.WorkspaceOf(ctx, user)
	if err != nil {
		return err
	}
	settings := w.SettingsOr()
	// The user picked this job, so only their own threshold can hold it back.
	if settings.Autonomy.Level == "threshold" && score < settings.Autonomy.Threshold {
		return nil
	}
	if !actions.MaySendAlone(ctx, user, settings, application) {
		return nil
	}
	left, err := actions.SendAllowance(ctx, user.ID, settings)
	if err != nil || left == 0 {
		return err
	}

	return Submit(ctx, user, application, "system")
}
