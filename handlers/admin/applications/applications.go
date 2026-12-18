// Package applications lists every user's applications for admins.
package applications

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Filters struct {
	Q      string `json:"q"`
	Stage  string `json:"stage"`
	UserID string `json:"userId"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Q, rule.Max(200)),
		rule.Field(&f.Stage, rule.In(append([]string{""}, models.Stages...)...)),
		rule.Field(&f.UserID, rule.Max(20)),
	)
}

func Index(r *web.Request) *web.Response {
	form, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	page, err := actions.AdminApplications(r, r.Page(25), form.Q, form.Stage, form.UserID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(page)
}
