package activations

import (
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Activation struct {
	Token string `json:"token"`
}

func (f *Activation) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Token, rule.Required, rule.Max(128)))
}

// Store spends the emailed link, activates the account, and signs the user in.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Activation]()
	if err != nil {
		return web.Fail(err)
	}

	token, err := actions.SpendAccountLink(r, form.Token, models.ActivationToken)
	if err != nil {
		return web.Fail(err)
	}

	user, err := model.Query[models.User]().WhereEq("email", token.Email).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if !user.IsActivated() {
		if err := model.Update(r, &user, db.Values{"email_verified_at": date.Now(r)}); err != nil {
			return web.Fail(err)
		}
	}

	if err := auth.Login(r, &user, true); err != nil {
		return web.Fail(err)
	}

	return web.JSON(actions.SessionOf(&user))
}
