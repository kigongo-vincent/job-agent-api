package sessions

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/apierror"
	"app/support/guards"
)

var (
	errInvalidCredentials = apierror.New(http.StatusUnauthorized, "invalid_credentials", "That email and password don't match.")
	errNotActivated       = apierror.New(http.StatusForbidden, "not_activated", "Activate your account first.")
	errSignedOut          = apierror.New(http.StatusUnauthorized, "unauthorized", "Please sign in.")
)

type Login struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *Login) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
	)
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Fail(errSignedOut)
	}

	return web.JSON(actions.SessionOf(user))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Login]()
	if err != nil {
		return web.Fail(err)
	}

	key := "login:" + form.Email + "|" + r.IP()
	if _, err := rate.Attempt(r, key, rate.PerMinute(5)); err != nil {
		return web.Fail(err)
	}

	user, err := auth.Validate[models.User](r, form.Email, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Fail(errInvalidCredentials)
	}
	if !user.IsActivated() {
		return web.Fail(errNotActivated.With(map[string]string{"email": user.Email}))
	}
	if user.IsSuspended() {
		return web.Fail(guards.ErrSuspended)
	}

	if err := auth.Login(r, user, true); err != nil {
		return web.Fail(err)
	}
	if err := rate.Clear(r, key); err != nil {
		r.Report(err)
	}

	return web.JSON(actions.SessionOf(user))
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
