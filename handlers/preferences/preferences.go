// Package preferences shows and changes what and where the agent searches.
package preferences

import (
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/support/forms"
)

type Preferences struct {
	Search forms.Search `json:"search"`
	Market forms.Market `json:"market"`
}

func Show(r *web.Request) *web.Response {
	workspace, err := actions.WorkspaceOf(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"search": workspace.SearchOr(), "market": workspace.MarketOr()})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Preferences]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	workspace, err := actions.WorkspaceOf(r, user)
	if err != nil {
		return web.Fail(err)
	}
	before := workspace.SearchOr().Titles
	workspace.Search = new(db.NewJSON(models.Search(form.Search)))
	workspace.Market = new(db.NewJSON(models.Market(form.Market)))
	if err := model.Save(r, workspace); err != nil {
		return web.Fail(err)
	}
	if _, err := actions.MatchJobs(r, user, workspace); err != nil {
		r.Report(err)
	}
	// The boards were only read for the roles people wanted until now.
	if slices.ContainsFunc(form.Search.Titles, func(t string) bool { return !slices.Contains(before, t) }) {
		if err := jobs.LookForNewRoles(r, user.ID); err != nil {
			r.Report(err)
		}
	}

	return web.JSON(map[string]any{"search": workspace.Search.V, "market": workspace.Market.V})
}
