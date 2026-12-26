// Package autoanswers suggests answers to the questions a draft still asks the user.
package autoanswers

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/applications"
	"app/models"
	"app/support/apierror"
)

type Form struct {
	Questions []string `json:"questions"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Questions, rule.Required, rule.Max(100), rule.Each(rule.Max(120))))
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
	if application.Draft == nil || application.Stage != "draft" {
		return web.Fail(apierror.ErrNotFound)
	}
	answers, err := actions.AutoAnswers(r, user, &application, form.Questions)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"answers": answers})
}
