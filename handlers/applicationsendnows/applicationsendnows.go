// Package applicationsendnows skips the undo window of a queued email
// application and sends it straight away.
package applicationsendnows

import (
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/handlers/applications"
	"app/jobs"
	"app/models"
	"app/support/apierror"
)

var errNotQueued = apierror.New(http.StatusConflict, "not_queued", "This application isn't waiting to be sent.")

func Store(r *web.Request) *web.Response {
	application, err := applications.Find(r, models.CurrentUser(r), r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}
	if application.Stage != "submitted" || application.SendAt == nil || application.GmailMessageID != nil {
		return web.Fail(errNotQueued)
	}
	if err := model.Update(r, &application, db.Values{"send_at": date.Now(r), "detail": "Sending from Gmail now"}); err != nil {
		return web.Fail(err)
	}
	// The delayed job still runs later and finds it already sent.
	if _, err := queue.Dispatch(r, jobs.SendApplication{ApplicationID: application.ID}); err != nil {
		return web.Fail(err)
	}

	return web.JSON(application)
}
