// Package answerhelp is the chat that turns what the user says into answers
// for the questions left on an employer's form. Nothing is saved.
package answerhelp

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/applications"
	"app/models"
	"app/support/formfill"
)

type Form struct {
	Fields []formfill.Field `json:"fields"`
	Chat   []actions.Turn   `json:"chat"`
	// OwnWords says the form was found to ban AI.
	OwnWords bool `json:"ownWords"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Fields, rule.Required, rule.Max(100)),
		rule.Field(&f.Chat, rule.Required, rule.Max(30)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	application, err := applications.Find(r, user, r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}
	help, err := actions.HelpAnswer(r, user, &application, form.Fields, form.Chat, form.OwnWords)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(help)
}
