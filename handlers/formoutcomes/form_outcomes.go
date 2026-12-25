// Package formoutcomes records what became of a form that the browser
// extension sends for the user, in the user's own browser.
package formoutcomes

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/applications"
	"app/models"
)

// Outcome is unsure right before the final click, then sent or blocked once
// their site has answered.
type Outcome struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
	URL    string `json:"url"`
}

func (o *Outcome) Rules() validation.Rules {
	return validation.For(o,
		rule.Field(&o.Status, rule.Required, rule.In(models.FormUnsure, models.FormSent, models.FormBlocked)),
		rule.Field(&o.Reason, rule.Max(500)),
		rule.Field(&o.URL, rule.Max(4000)),
	)
}

func Store(r *web.Request) *web.Response {
	outcome, err := r.Validate[Outcome]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	application, err := applications.Find(r, user, r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}

	_, err = actions.ChangeForm(r, user, application.ID, func(ctx context.Context, a *models.Application, draft *models.Draft) (db.Values, error) {
		if a.Stage != "draft" || actions.FormAddress(a) == "" {
			return nil, actions.ErrFormUnavailable
		}
		form := draft.Form
		if outcome.Status == models.FormUnsure {
			// Marked before it goes: if the browser closes halfway, it still
			// counts as maybe sent, and is never sent again.
			if err := actions.FormFree(ctx, a); err != nil {
				return nil, err
			}
			form.Status, form.Reason, form.URL = models.FormUnsure, "It may have been sent, but their site didn't confirm it. Check before you apply again.", outcome.URL
			return nil, nil
		}
		if form.Status != models.FormUnsure {
			return nil, actions.ErrFormUnavailable
		}
		form.Status, form.Reason = outcome.Status, outcome.Reason
		if outcome.Status == models.FormBlocked {
			return nil, nil
		}

		return db.Values{"stage": "submitted", "detail": "Sent through their form", "missing": 0, "needs": nil, "updated_by": "user", "submitted_at": date.Now(ctx)}, nil
	})
	if err != nil {
		return web.Fail(err)
	}

	application, err = applications.Find(r, user, application.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(application)
}
