package registrations

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/apierror"
)

var errEmailTaken = apierror.New(http.StatusConflict, "email_taken", "An account with this email already exists.").
	With(map[string]string{"email": "An account with this email already exists."})

type SignUp struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *SignUp) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password),
	)
}

// Store creates an account that stays inactive until the emailed link is opened.
// Signing up again before activating replaces the name and password and resends the link.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[SignUp]()
	if err != nil {
		return web.Fail(err)
	}

	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	user, err := model.Query[models.User]().WhereEq("email", form.Email).First(r)
	switch {
	case db.IsNotFound(err):
		user = models.User{Name: form.Name, Email: form.Email, Password: &hashed}
		err = model.Create(r, &user)
	case err != nil:
	case user.IsActivated():
		return web.Fail(errEmailTaken)
	default:
		err = model.Update(r, &user, db.Values{"name": form.Name, "password": hashed})
	}
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.SendAccountLink(r, &user, models.ActivationToken); err != nil {
		return web.Fail(err)
	}

	return web.Created(map[string]string{"email": user.Email})
}
