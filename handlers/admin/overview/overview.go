// Package overview serves the admin console's dashboard.
package overview

import (
	"cmp"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type Range struct {
	Days int `json:"days"`
}

func (f *Range) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Days, rule.In(0, 7, 30, 90)))
}

func Show(r *web.Request) *web.Response {
	form, err := r.Query[Range]()
	if err != nil {
		return web.Fail(err)
	}
	overview, err := actions.AdminOverviewOf(r, cmp.Or(form.Days, 30))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(overview)
}
