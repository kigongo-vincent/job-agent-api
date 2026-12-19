// Package formpages shows an employer's application page inside the app, with
// what the user needs to fill it in.
package formpages

import (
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
	// Fillable is whether the browser extension may fill it in.
	Fillable bool                `json:"fillable"`
	Details  []models.FormAnswer `json:"details"`
	Files    []actions.FormFile  `json:"files"`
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
	at, framed := s.Sites.Framed(r, address, s.FrontendURL)

	return web.JSON(page{URL: at, Framed: framed, Fillable: formfill.Fillable(address), Details: details, Files: files})
}
