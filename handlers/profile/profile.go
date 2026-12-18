// Package profile shows and changes the user's résumé after onboarding.
package profile

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/forms"
)

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	workspace, err := actions.WorkspaceOf(r, user)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(workspace.ResumeOr(user))
}

// Update saves the résumé, renames the account to match, and re-scores jobs.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[forms.Resume]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	workspace, err := actions.WorkspaceOf(r, user)
	if err != nil {
		return web.Fail(err)
	}
	resume := models.Resume(form)
	workspace.Resume = new(db.NewJSON(resume))
	if err := model.Save(r, workspace); err != nil {
		return web.Fail(err)
	}
	if resume.FullName != user.Name {
		if err := model.Update(r, user, db.Values{"name": resume.FullName}); err != nil {
			return web.Fail(err)
		}
	}
	if _, err := actions.MatchJobs(r, user, workspace); err != nil {
		r.Report(err)
	}

	return web.JSON(resume)
}
