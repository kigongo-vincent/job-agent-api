// Package home is the dashboard summary: what the agent is doing and what needs the user.
package home

import (
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/markets"
)

// RunEvery is how often the agent looks for new jobs.
const RunEvery = 6 * time.Hour

type NextStep struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Done  bool   `json:"done"`
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	workspace, err := actions.WorkspaceOf(r, user)
	if err != nil {
		return web.Fail(err)
	}

	matches := model.Query[models.JobMatch]().WhereEq("user_id", user.ID)
	discovered, err := matches.WhereNe("state", "skipped").WhereNull("blocker").
		WhereRaw("job_posting_id in (select id from job_postings where deadline is null or deadline > ?)", date.Now(r)).WhereGe("score", actions.FairMatch).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	reviewed, err := model.Query[models.JobMatch]().WhereEq("user_id", user.ID).WhereNe("state", "new").Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	lastMatch, err := model.Query[models.JobMatch]().WhereEq("user_id", user.ID).Latest("updated_at").First(r)
	var lastRunAt *time.Time
	if err == nil {
		lastRunAt = &lastMatch.UpdatedAt
	}

	applications := func() *model.Builder[models.Application] {
		return model.Query[models.Application]().WhereEq("user_id", user.ID)
	}
	needsYou, err := applications().WhereEq("stage", "draft").Count(r)
	if err != nil {
		return web.Fail(err)
	}
	sent, err := applications().WhereNe("stage", "draft").Count(r)
	if err != nil {
		return web.Fail(err)
	}
	interviews, err := model.Query[models.Interview]().WhereEq("user_id", user.ID).WhereGe("at", date.Now(r)).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	drafted, err := applications().WhereNotNull("draft").Latest("updated_at").Limit(50).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	answered := slices.ContainsFunc(drafted, func(a models.Application) bool {
		return slices.ContainsFunc(a.Draft.V.Questions, func(q models.DraftQuestion) bool { return q.Answer != "" })
	})

	settings := workspace.SettingsOr()
	market := workspace.MarketOr()
	status := "running"
	switch {
	case settings.Paused:
		status = "paused"
	case lastRunAt == nil:
		status = "warming_up"
	}
	var nextRunAt *time.Time
	if status == "running" {
		next := lastRunAt.Add(RunEvery)
		nextRunAt = &next
	}
	sources := 0
	if country, ok := markets.Find(market.CountryCode); ok {
		sources = country.Sources
	}
	if market.IncludeRemote {
		sources += 9
	}

	return web.JSON(map[string]any{
		"firstName": strings.Fields(user.Name + " ")[0],
		"agent": map[string]any{
			"status":        status,
			"sourcesActive": sources,
			"lastRunAt":     lastRunAt,
			"nextRunAt":     nextRunAt,
		},
		"counts": map[string]int{
			"needsYou":   needsYou,
			"discovered": discovered,
			"sent":       sent,
			"interviews": interviews,
		},
		"nextSteps": []NextStep{
			{"profile", "Profile confirmed", "", workspace.Resume != nil},
			{"gmail", "Connect Gmail to apply by email", "Without it, applications stay as drafts.", user.GoogleGrants.V.GmailSend},
			{"answers", "Fill your answer bank", "Salary expectations, notice period and work authorization unblock most forms.", answered},
			{"review", "Review your first matches", "Approve or skip, and the agent learns your taste.", reviewed},
		},
	})
}
