// Package secrets lets admins save the credentials the app uses, overriding
// the environment. Values go in but never come back out.
package secrets

import (
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/support/apierror"
)

var errBadName = apierror.New(http.StatusUnprocessableEntity, "invalid_secret_name", "Use capital letters, digits and underscores, starting with a letter.")

func Index(r *web.Request) *web.Response {
	states, err := actions.SecretStates(r)
	if err != nil {
		return web.Fail(err)
	}

	// AI keys are set in Admin → AI, next to the link and model they go with.
	shown := []actions.SecretState{}
	for _, st := range states {
		if st.Name != actions.SecretAnthropicKey && st.Name != actions.SecretAIKey {
			shown = append(shown, st)
		}
	}

	return web.JSON(shown)
}

type Value struct {
	Value string `json:"value"`
}

func (f *Value) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Value, rule.Required, rule.Max(4000)))
}

func Update(r *web.Request) *web.Response {
	name := r.PathValue("name")
	if !actions.SecretName.MatchString(name) {
		return web.Fail(errBadName)
	}
	form, err := r.Validate[Value]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.SaveSecret(r, name, form.Value); err != nil {
		return web.Fail(err)
	}

	return Index(r)
}

func Destroy(r *web.Request) *web.Response {
	if err := actions.ForgetSecret(r, r.PathValue("name")); err != nil {
		return web.Fail(err)
	}

	return Index(r)
}
