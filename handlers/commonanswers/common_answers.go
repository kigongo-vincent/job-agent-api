// Package commonanswers is what the user answers once, for every employer's form.
package commonanswers

import (
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Form models.CommonAnswers

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.PreferredName, rule.Max(120)),
		rule.Field(&f.Nationality, rule.Max(80)),
		rule.Field(&f.WorkCountries, rule.Max(40), rule.Each(rule.Max(80))),
		rule.Field(&f.NoticePeriod, rule.Max(80)),
		rule.Field(&f.SalaryCurrency, rule.Max(3)),
		rule.Field(&f.Relocate, rule.In("", "yes", "no")),
		rule.Field(&f.Travel, rule.In("", "yes", "no")),
		rule.Field(&f.Gender, rule.In("", "female", "male", "nonbinary", "private")),
	)
}

func Show(r *web.Request) *web.Response {
	workspace, err := actions.WorkspaceOf(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(workspace.AnswersOr())
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	workspace, err := actions.WorkspaceOf(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}
	answers := models.CommonAnswers(form)
	if answers.WorkCountries == nil {
		answers.WorkCountries = []string{}
	}
	answers.SalaryCurrency = strings.ToUpper(answers.SalaryCurrency)
	if err := model.Update(r, workspace, db.Values{"common_answers": db.NewJSON(answers)}); err != nil {
		return web.Fail(err)
	}

	return web.JSON(answers)
}
