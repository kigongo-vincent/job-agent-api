// Package lookups searches the web for something the user asks about while
// answering an employer's form. Nothing is saved.
package lookups

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/applications"
	"app/models"
)

type Form struct {
	// Question is the one on the form, if there is one.
	Question string         `json:"question"`
	Chat     []actions.Turn `json:"chat"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Question, rule.Max(4000)),
		rule.Field(&f.Chat, rule.Required, rule.Max(10)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if _, err := applications.Find(r, user, r.PathValue("application")); err != nil {
		return web.Fail(err)
	}
	found, err := actions.LookUp(r, user, form.Question, form.Chat)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]string{"found": found})
}
