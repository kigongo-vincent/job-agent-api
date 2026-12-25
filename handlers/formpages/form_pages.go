// Package formpages shows an employer's application page inside the app, with
// what the user needs to fill it in.
package formpages

import (
	"errors"

	"go.laravel.com/web"

	"app/actions"
	"app/handlers/applications"
	"app/models"
	"app/services"
	"app/support/apierror"
	"app/support/formfill"
)

type page struct {
	URL string `json:"url"`
	// Framed is whether their site lets the app show it.
	Framed bool `json:"framed"`
	// Advert is set when it's only a job board's page about the job.
	Advert bool `json:"advert"`
	// Fillable is whether the browser extension may fill it in.
	Fillable bool `json:"fillable"`
	// MaybeSent means it may have gone already, so it mustn't be sent again.
	MaybeSent bool                `json:"maybeSent"`
	Details   []models.FormAnswer `json:"details"`
	Files     []actions.FormFile  `json:"files"`
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	application, err := applications.Find(r, user, r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}
	address := actions.FormAddress(&application)
	if address == "" {
		return web.Fail(apierror.ErrNotFound)
	}
	if err := actions.RefreshDraft(r, user, &application); err != nil {
		return web.Fail(err)
	}
	details, files, err := actions.FormDetails(r, user, &application)
	if err != nil {
		return web.Fail(err)
	}
	s := services.From(r)
	place := s.Sites.Find(r, address, s.FrontendURL)
	if !place.Advert && place.URL != address {
		if err := actions.KeepFormAddress(r, user, application.ID, place.URL); err != nil {
			return web.Fail(err)
		}
	}

	maybeSent := errors.Is(actions.FormFree(r, &application), actions.ErrFormMaybeSent)

	return web.JSON(page{MaybeSent: maybeSent, URL: place.URL, Framed: place.Framed, Advert: place.Advert, Fillable: formfill.Fillable(place.URL), Details: details, Files: files})
}
