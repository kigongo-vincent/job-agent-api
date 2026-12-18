// Package feedback lets admins read and clear notes users sent from the app.
package feedback

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Filters struct {
	Q    string `json:"q"`
	Kind string `json:"kind"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Q, rule.Max(200)), rule.Field(&f.Kind, rule.Max(40)))
}

func Index(r *web.Request) *web.Response {
	form, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	page, err := actions.AdminFeedbackList(r, r.Page(25), form.Q, form.Kind)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(page)
}

func Destroy(r *web.Request) *web.Response {
	note, err := model.Query[models.Feedback]().WhereEq("id", r.PathValue("feedback")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &note); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
