// Package jobwebsearches lets people ask the agent to search the web for jobs now.
package jobwebsearches

import (
	"net/http"

	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/support/apierror"
)

var errRunning = apierror.New(http.StatusConflict, "search_running", "A web search is already running.")

// Store queues a web job search. Its progress streams as agent activity.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	running, err := actions.WebSearchRunning(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if running {
		return web.Fail(errRunning)
	}
	if err := actions.AllowAI(r, user, actions.AIJobSearch); err != nil {
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, jobs.SearchJobsWithAI{UserID: user.ID}); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]bool{"queued": true}).WithStatus(http.StatusAccepted)
}
