// Package useremails lets admins resend an account email to a user.
package useremails

import (
	"net/http"
	"strconv"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/apierror"
)

var errAlreadyActive = apierror.New(http.StatusConflict, "already_active", "This account is already activated.")

type Send struct {
	Kind string `json:"kind"`
}

func (f *Send) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Kind, rule.Required, rule.In("activation", "reset")))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Send]()
	if err != nil {
		return web.Fail(err)
	}
	id, err := strconv.ParseInt(r.PathValue("user"), 10, 64)
	if err != nil {
		return web.Fail(apierror.ErrNotFound)
	}
	user, err := model.Query[models.User]().WhereEq("id", id).First(r)
	if err != nil {
		return web.Fail(err)
	}

	kind := models.ResetToken
	if form.Kind == "activation" {
		if user.IsActivated() {
			return web.Fail(errAlreadyActive)
		}
		kind = models.ActivationToken
	}
	if err := actions.SendAccountLink(r, &user, kind); err != nil {
		return web.Fail(err)
	}

	return web.Created(map[string]string{"email": user.Email})
}
