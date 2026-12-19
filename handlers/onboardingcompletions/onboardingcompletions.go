package onboardingcompletions

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/jobs"
	"app/models"
)

// Store finishes onboarding, matches the jobs already found, and sends the
// crawler out for the roles the user just asked for.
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
		if err := jobs.LookForNewRoles(r, user.ID); err != nil {
			r.Report(err)
		}
	}
	if _, err := actions.MatchJobs(r, user, workspace); err != nil {
		r.Report(err)
	}

	return web.JSON(actions.SessionOf(user))
}
