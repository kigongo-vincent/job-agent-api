// Package aiusers lets admins set one person's monthly AI allowance.
package aiusers

import (
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/support/apierror"
)

// Cap is the user's own monthly allowance in cents: null goes back to the
// default, 0 turns AI off for them.
type Cap struct {
	CapCents *int `json:"capCents"`
}

func (f *Cap) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.CapCents, rule.Between(0, 100_000)))
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Cap]()
	if err != nil {
		return web.Fail(err)
	}
	n, err := db.Table("users").WhereEq("id", r.PathValue("user")).Update(r, db.Values{"ai_cap_cents": form.CapCents})
	if err != nil {
		return web.Fail(err)
	}
	if n == 0 {
		return web.Fail(apierror.ErrNotFound)
	}

	return web.JSON(map[string]any{"capCents": form.CapCents})
}
