package passwordresetlinks

import (
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Forgot struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *Forgot) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email))
}

// Store emails a reset link. It answers the same whether or not the account exists.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Forgot]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := rate.Attempt(r, "reset:"+form.Email, rate.PerMinute(3)); err != nil {
		return web.Fail(err)
	}

	user, err := model.Query[models.User]().WhereEq("email", form.Email).First(r)
	if err == nil {
		err = actions.SendAccountLink(r, &user, models.ResetToken)
	}
	if err != nil {
		r.Report(err)
	}

	return web.NoContent().WithStatus(202)
}
