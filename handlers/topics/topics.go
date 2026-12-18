// Package topics keeps the user's list of things to study before interviews.
package topics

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

type NewTopic struct {
	Label string `json:"label"`
}

func (f *NewTopic) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Label, rule.Required, rule.Max(255)))
}

type Tick struct {
	Done bool `json:"done"`
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewTopic]()
	if err != nil {
		return web.Fail(err)
	}

	topic := models.Topic{UserID: models.CurrentUser(r).ID, Label: form.Label}
	if err := model.Create(r, &topic); err != nil {
		return web.Fail(err)
	}

	return prep.Respond(r).WithStatus(201)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Bind[Tick]()
	if err != nil {
		return web.Fail(err)
	}

	topic, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &topic, db.Values{"done": form.Done}); err != nil {
		return web.Fail(err)
	}

	return prep.Respond(r)
}

func Destroy(r *web.Request) *web.Response {
	topic, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &topic); err != nil {
		return web.Fail(err)
	}

	return prep.Respond(r)
}

func find(r *web.Request) (models.Topic, error) {
	topic, err := model.Query[models.Topic]().
		WhereEq("user_id", models.CurrentUser(r).ID).
		WhereEq("id", r.PathValue("topic")).
		First(r)
	if db.IsNotFound(err) {
		return topic, apierror.ErrNotFound
	}

	return topic, err
}
