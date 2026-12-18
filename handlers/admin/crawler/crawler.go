// Package crawler lets admins watch and steer the job crawler.
package crawler

import (
	"maps"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Source struct {
	Name       string      `json:"name"`
	Enabled    bool        `json:"enabled"`
	EveryHours int         `json:"everyHours"`
	NextRunAt  *time.Time  `json:"nextRunAt"`
	Postings   int         `json:"postings"`
	LastRun    *RunSummary `json:"lastRun"`
}

// RunSummary is a run without its log.
type RunSummary struct {
	ID         string     `json:"id"`
	Source     string     `json:"source"`
	Trigger    string     `json:"trigger"`
	Status     string     `json:"status"`
	Found      int        `json:"found"`
	Imported   int        `json:"imported"`
	Error      *string    `json:"error"`
	LastLine   string     `json:"lastLine"`
	StartedAt  *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

func Summarize(run models.CrawlerRun) RunSummary {
	s := RunSummary{
		ID: run.ID, Source: run.Source, Trigger: run.Trigger, Status: run.Status, Found: run.Found, Imported: run.Imported,
		Error: run.Error, StartedAt: run.StartedAt, FinishedAt: run.FinishedAt, CreatedAt: run.CreatedAt,
	}
	if lines := run.Log.V; len(lines) > 0 {
		s.LastLine = lines[len(lines)-1].Text
	}

	return s
}

type State struct {
	Paused         bool         `json:"paused"`
	ExtraTitles    []string     `json:"extraTitles"`
	SearchedTitles []string     `json:"searchedTitles"`
	Sources        []Source     `json:"sources"`
	Runs           []RunSummary `json:"runs"`
	Active         int          `json:"active"`
	Postings       int          `json:"postings"`
	NewToday       int          `json:"newToday"`
}

func Show(r *web.Request) *web.Response {
	state, err := stateOf(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(state)
}

type Changes struct {
	Paused      *bool                           `json:"paused"`
	ExtraTitles *[]string                       `json:"extraTitles"`
	Sources     map[string]models.CrawlerSource `json:"sources"`
}

func (f *Changes) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ExtraTitles, rule.Max(50), rule.Each(rule.Required, rule.Max(80))),
	)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Changes]()
	if err != nil {
		return web.Fail(err)
	}
	settings, err := actions.CrawlerSettingsOf(r)
	if err != nil {
		return web.Fail(err)
	}

	values := db.Values{}
	if form.Paused != nil {
		values["paused"] = *form.Paused
	}
	if form.ExtraTitles != nil {
		values["extra_titles"] = db.NewJSON(*form.ExtraTitles)
	}
	if form.Sources != nil {
		sources := maps.Clone(settings.Sources.V)
		for name, change := range form.Sources {
			if _, ok := sources[name]; !ok {
				return web.Fail(actions.ErrUnknownSource)
			}
			change.EveryHours = min(max(change.EveryHours, 1), 168)
			sources[name] = change
		}
		values["sources"] = db.NewJSON(sources)
	}
	if err := model.Update(r, &settings, values); err != nil {
		return web.Fail(err)
	}

	return Show(r)
}

func stateOf(r *web.Request) (State, error) {
	settings, err := actions.CrawlerSettingsOf(r)
	if err != nil {
		return State{}, err
	}
	searched, err := actions.CrawlTitles(r, models.CrawlerSettings{})
	if err != nil {
		return State{}, err
	}
	state := State{Paused: settings.Paused, ExtraTitles: settings.ExtraTitles.V, SearchedTitles: searched, Sources: []Source{}, Runs: []RunSummary{}}

	counts, err := db.Select[struct {
		Source string
		Count  int
	}](r, "select source, count(*)::int as count from job_postings where external_id is not null group by source")
	if err != nil {
		return state, err
	}
	postings := map[string]int{}
	for _, c := range counts {
		postings[c.Source] = c.Count
	}

	for _, name := range actions.SourceNames() {
		config := settings.Sources.V[name]
		source := Source{Name: name, Enabled: config.Enabled, EveryHours: config.EveryHours, Postings: postings[name]}
		state.Postings += postings[name]
		if config.Enabled && !settings.Paused {
			next, err := actions.NextCrawlAt(r, name, config)
			if err != nil {
				return state, err
			}
			if next.IsZero() {
				next = date.Now(r)
			}
			source.NextRunAt = &next
		}
		last, err := model.Query[models.CrawlerRun]().WhereEq("source", name).OrderByDesc("created_at").First(r)
		if err == nil {
			summary := Summarize(last)
			source.LastRun = &summary
		} else if !db.IsNotFound(err) {
			return state, err
		}
		state.Sources = append(state.Sources, source)
	}

	runs, err := model.Query[models.CrawlerRun]().OrderByDesc("created_at").Limit(30).Get(r)
	if err != nil {
		return state, err
	}
	for _, run := range runs {
		state.Runs = append(state.Runs, Summarize(run))
	}
	if state.Active, err = model.Query[models.CrawlerRun]().WhereIn("status", models.CrawlActive).Count(r); err != nil {
		return state, err
	}
	today, err := db.SelectOne[struct{ Count int }](r, "select count(*)::int as count from job_postings where external_id is not null and created_at > now() - interval '24 hours'")
	state.NewToday = today.Count

	return state, err
}
