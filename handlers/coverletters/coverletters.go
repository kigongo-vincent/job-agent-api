// Package coverletters writes, edits and removes the cover letter of a draft
// application.
package coverletters

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/applications"
	"app/handlers/drafts"
	"app/models"
)

type Request struct {
	Tone string `json:"tone"`
}

func (f *Request) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Tone, rule.In(actions.CoverLetterTones...)))
}

// Store writes a fresh letter, replacing any earlier one.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Request]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	application, err := applications.Find(r, user, r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.WriteCoverLetter(r, user, &application, form.Tone); err != nil {
		return web.Fail(err)
	}

	return web.JSON(drafts.Of(r, application))
}

type Edit struct {
	Text string `json:"text"`
}

func (f *Edit) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Text, rule.Required, rule.Max(8000)))
}

// Update saves the user's own wording and re-typesets the PDF.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Edit]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	application, err := applications.Find(r, user, r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}
	tone := "warm"
	if application.Draft != nil && application.Draft.V.CoverLetter != nil {
		tone = application.Draft.V.CoverLetter.Tone
	}
	if err := actions.SaveCoverLetter(r, user, &application, form.Text, "edited", tone, "user"); err != nil {
		return web.Fail(err)
	}

	return web.JSON(drafts.Of(r, application))
}

func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	application, err := applications.Find(r, user, r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RemoveCoverLetter(r, user, &application); err != nil {
		return web.Fail(err)
	}

	return web.JSON(drafts.Of(r, application))
}
