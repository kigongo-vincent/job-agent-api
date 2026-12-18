package insights

import (
	"cmp"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Period struct {
	Period string `json:"period"`
}

func (f *Period) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Period, rule.In("", "7d", "30d", "90d")))
}

func Show(r *web.Request) *web.Response {
	form, err := r.Query[Period]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	workspace, err := actions.WorkspaceOf(r, user)
	if err != nil {
		return web.Fail(err)
	}
	insights, err := actions.InsightsFor(r, user, workspace, cmp.Or(form.Period, "30d"))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(insights)
}
