package onboardingcompletions

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Store finishes onboarding and runs the first match, so the job list isn't empty.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	workspace, err := actions.WorkspaceOf(r, user)
	if err != nil {
		return web.Fail(err)
	}
	workspace.Advance("done")
	if workspace.Settings == nil {
		workspace.Settings = new(db.NewJSON(workspace.SettingsOr()))
	}
	if err := model.Save(r, workspace); err != nil {
		return web.Fail(err)
	}

	if user.OnboardedAt == nil {
		if err := model.Update(r, user, db.Values{"onboarded_at": date.Now(r)}); err != nil {
			return web.Fail(err)
		}
	}
	if _, err := actions.MatchJobs(r, user, workspace); err != nil {
		r.Report(err)
	}

	return web.JSON(actions.SessionOf(user))
}
