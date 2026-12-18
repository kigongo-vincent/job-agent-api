// Package crawlerruns lets admins start, follow and stop crawler runs.
package crawlerruns

import (
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/admin/crawler"
	"app/jobs"
	"app/models"
	"app/support/apierror"
)

type NewRun struct {
	Source string `json:"source"`
}

func (f *NewRun) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Source, rule.Required, rule.Max(50)))
}

// Store starts a run for one board, or for every enabled board with "all".
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewRun]()
	if err != nil {
		return web.Fail(err)
	}
	sources := []string{form.Source}
	if form.Source == "all" {
		settings, err := actions.CrawlerSettingsOf(r)
		if err != nil {
			return web.Fail(err)
		}
		sources = nil
		for _, name := range actions.SourceNames() {
			if settings.Sources.V[name].Enabled {
				sources = append(sources, name)
			}
		}
	}

	started := []crawler.RunSummary{}
	for _, source := range sources {
		run, err := actions.StartCrawl(r, source, "admin")
		if errors.Is(err, actions.ErrCrawlRunning) && form.Source == "all" {
			continue
		}
		if err != nil {
			return web.Fail(err)
		}
		if _, err := queue.Dispatch(r, jobs.CrawlJobs{RunID: run.ID}); err != nil {
			return web.Fail(err)
		}
		started = append(started, crawler.Summarize(run))
	}

	return web.Created(started)
}

// Show returns one run with its full log.
func Show(r *web.Request) *web.Response {
	run, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(run)
}

// Destroy stops a run that hasn't finished.
func Destroy(r *web.Request) *web.Response {
	run, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.CancelCrawl(r, &run); err != nil {
		return web.Fail(err)
	}

	return web.JSON(run)
}

func find(r *web.Request) (models.CrawlerRun, error) {
	run, err := model.Query[models.CrawlerRun]().WhereEq("id", r.PathValue("run")).First(r)
	if db.IsNotFound(err) {
		return run, apierror.ErrNotFound
	}

	return run, err
}
