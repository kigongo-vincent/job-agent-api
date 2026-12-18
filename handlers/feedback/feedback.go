package feedback

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type Note struct {
	Kind    string  `json:"kind"`
	Message string  `json:"message"`
	Page    *string `json:"page"`
}

func (f *Note) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Kind, rule.Required, rule.Max(40)),
		rule.Field(&f.Message, rule.Required, rule.Max(5000)),
		rule.Field(&f.Page, rule.Max(500)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Note]()
	if err != nil {
		return web.Fail(err)
	}

	note := models.Feedback{Kind: form.Kind, Message: form.Message, Page: form.Page}
	if user := models.CurrentUser(r); user != nil {
		note.UserID = &user.ID
	}
	if err := model.Create(r, &note); err != nil {
		return web.Fail(err)
	}

	return web.NoContent().WithStatus(201)
}
