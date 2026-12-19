package jobs

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/models"
)

// AutoApply applies to one user's best new matches, and sends the drafts that
// are ready, without waiting for approval.
type AutoApply struct {
	UserID int64
}

func (AutoApply) JobName() string { return "applications.auto-apply" }

// One run at a time per user, so a job is never applied to twice.
func (j AutoApply) UniqueID() string { return fmt.Sprint(j.UserID) }

func (AutoApply) JobOptions() queue.Options {
	return queue.Options{Tries: 1, UniqueFor: 10 * time.Minute, Timeout: 5 * time.Minute}
}

func (j AutoApply) Handle(ctx context.Context) error {
	user, err := model.Query[models.User]().WhereEq("id", j.UserID).WhereNull("suspended_at").First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	w, err := actions.WorkspaceOf(ctx, &user)
	if err != nil {
		return err
	}
	settings := w.SettingsOr()
	if _, auto := actions.AutoScore(settings.Autonomy); !auto || actions.IsPaused(ctx, settings) {
		return nil
	}

	limit, err := actions.PrepareAllowance(ctx, user.ID, settings)
	if err != nil {
		return err
	}
	matches, err := actions.JobsToApplyTo(ctx, &user, settings, limit)
	if err != nil {
		return err
	}
	for i := range matches {
		application, err := actions.StartApplication(ctx, &user, matches[i])
		if err != nil {
			return err
		}
		if err := model.Update(ctx, &matches[i], db.Values{"state": "applied"}); err != nil {
			return err
		}
		if err := Continue(ctx, &user, application, matches[i].Score); err != nil {
			return err
		}
	}

	return j.sendReady(ctx, &user, settings)
}

func (AutoApply) sendReady(ctx context.Context, user *models.User, settings models.Settings) error {
	left, err := actions.SendAllowance(ctx, user.ID, settings)
	if err != nil || left == 0 {
		return err
	}
	if err := actions.ReleaseStuckPolish(ctx, user.ID); err != nil {
		return err
	}
	drafts, err := actions.ReadyDrafts(ctx, user.ID)
	if err != nil {
		return err
	}
	for i := range drafts {
		if left == 0 {
			break
		}
		ok, err := actions.MayApplyStill(ctx, user, settings, &drafts[i])
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if err := actions.EnsureCoverLetter(ctx, user, &drafts[i]); err != nil {
			return err
		}
		if err := Submit(ctx, user, &drafts[i], "system"); err != nil {
			return err
		}
		left--
	}

	forms, err := actions.ReadyForms(ctx, user, settings)
	if err != nil {
		return err
	}
	for _, form := range forms[:min(left, len(forms))] {
		if _, err := queue.Dispatch(ctx, FillForm{ApplicationID: form.ID, Send: true, Alone: true}); err != nil {
			return err
		}
	}

	return nil
}
