package passwordresets

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Reset struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (f *Reset) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required, rule.Max(128)),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password),
	)
}

// Store sets a new password. Opening the link proves the user owns the inbox,
// so it activates the account too. The new hash signs out every other session.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Reset]()
	if err != nil {
		return web.Fail(err)
	}

	token, err := actions.SpendAccountLink(r, form.Token, models.ResetToken)
	if err != nil {
		return web.Fail(err)
	}

	user, err := model.Query[models.User]().WhereEq("email", token.Email).First(r)
	if err != nil {
		return web.Fail(err)
	}

	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	values := db.Values{"password": hashed}
	if !user.IsActivated() {
		values["email_verified_at"] = date.Now(r)
	}
	if err := model.Update(r, &user, values); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
