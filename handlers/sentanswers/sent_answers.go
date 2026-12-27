// Package sentanswers keeps what the user put in an employer's form, so later
// forms can be answered with it.
package sentanswers

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/applications"
	"app/models"
	"app/support/formfill"
)

type Form struct {
	Fields []struct {
		Label string `json:"label"`
		Kind  string `json:"kind"`
		Value string `json:"value"`
	} `json:"fields"`
	// OwnWords says the form bans AI, so the user wrote these themselves.
	OwnWords bool `json:"ownWords"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Fields, rule.Required, rule.Max(200)))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	application, err := applications.Find(r, user, r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}
	fields := make([]formfill.Field, 0, len(form.Fields))
	for _, f := range form.Fields {
		if len(f.Label) <= 1000 && len(f.Value) <= 5000 {
			fields = append(fields, formfill.Field{Label: f.Label, Kind: f.Kind, Value: f.Value})
		}
	}
	if err := actions.RememberAnswers(r, user, application.ID, fields, form.OwnWords); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
