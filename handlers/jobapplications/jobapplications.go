// Package jobapplications starts and undoes applying to a matched job.
package jobapplications

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/support/apierror"
)

var errFlagged = apierror.New(http.StatusUnprocessableEntity, "flagged", "This job looks like a scam, so the agent won't apply.")

// Store starts an application as a draft holding everything the job asks for.
// Flagged jobs are never applied to.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	match, err := find(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if len(match.JobPosting.Flags.V) > 0 {
		return web.Fail(errFlagged)
	}

	existing, err := model.Query[models.Application]().
		WhereEq("user_id", user.ID).
		WhereEq("job_posting_id", match.JobPostingID).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if !existing {
		application, err := actions.StartApplication(r, user, match)
		if err != nil {
			return web.Fail(err)
		}
		if err := jobs.SubmitIfAllowed(r, user, application, match.Score); err != nil {
			return web.Fail(err)
		}
	}

	if err := model.Update(r, &match, db.Values{"state": "applied"}); err != nil {
		return web.Fail(err)
	}

	return web.JSON(actions.JobOf(match))
}

// Destroy undoes an apply: the job goes back to the list and its application is removed.
func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	match, err := find(r, user)
	if err != nil {
		return web.Fail(err)
	}

	if _, err := model.Query[models.Application]().
		WhereEq("user_id", user.ID).
		WhereEq("job_posting_id", match.JobPostingID).
		Delete(r); err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &match, db.Values{"state": "new"}); err != nil {
		return web.Fail(err)
	}

	return web.JSON(actions.JobOf(match))
}

func find(r *web.Request, user *models.User) (models.JobMatch, error) {
	match, err := actions.MatchOf(r, user, r.PathValue("job"))
	if db.IsNotFound(err) {
		return match, apierror.ErrNotFound
	}

	return match, err
}
