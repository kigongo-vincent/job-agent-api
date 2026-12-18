// Package stories keeps the user's reusable STAR answers.
package stories

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/prep"
	"app/models"
	"app/support/apierror"
)

type Story struct {
	Title      string `json:"title"`
	Competency string `json:"competency"`
	Situation  string `json:"situation"`
	Action     string `json:"action"`
	Result     string `json:"result"`
}

func (f *Story) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
		rule.Field(&f.Competency, rule.Required, rule.In(models.Competencies...)),
		rule.Field(&f.Situation, rule.Max(5000)),
		rule.Field(&f.Action, rule.Max(5000)),
		rule.Field(&f.Result, rule.Max(5000)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Story]()
	if err != nil {
		return web.Fail(err)
	}

	story := models.Story{
		UserID:     models.CurrentUser(r).ID,
		Title:      form.Title,
		Competency: form.Competency,
		Situation:  form.Situation,
		Action:     form.Action,
		Result:     form.Result,
	}
	if err := model.Create(r, &story); err != nil {
		return web.Fail(err)
	}

	return prep.Respond(r).WithStatus(201)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Story]()
	if err != nil {
		return web.Fail(err)
	}

	story, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	err = model.Update(r, &story, db.Values{
		"title":      form.Title,
		"competency": form.Competency,
		"situation":  form.Situation,
		"action":     form.Action,
		"result":     form.Result,
	})
	if err != nil {
		return web.Fail(err)
	}

	return prep.Respond(r)
}

func Destroy(r *web.Request) *web.Response {
	story, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &story); err != nil {
		return web.Fail(err)
	}

	return prep.Respond(r)
}

func find(r *web.Request) (models.Story, error) {
	story, err := model.Query[models.Story]().
		WhereEq("user_id", models.CurrentUser(r).ID).
		WhereEq("id", r.PathValue("story")).
		First(r)
	if db.IsNotFound(err) {
		return story, apierror.ErrNotFound
	}

	return story, err
}
