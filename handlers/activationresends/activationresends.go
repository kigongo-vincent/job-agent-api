package activationresends

import (
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Resend struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *Resend) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email))
}

// Store sends a new activation link. It answers the same whether or not the
// account exists, so the form can't be used to discover accounts.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Resend]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := rate.Attempt(r, "activation:"+form.Email, rate.PerMinute(3)); err != nil {
		return web.Fail(err)
	}

	user, err := model.Query[models.User]().WhereEq("email", form.Email).First(r)
	if err == nil && !user.IsActivated() {
		err = actions.SendAccountLink(r, &user, models.ActivationToken)
	}
	if err != nil {
		r.Report(err)
	}

	return web.NoContent().WithStatus(202)
}
