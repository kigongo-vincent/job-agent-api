// Package coverletterfiles downloads the PDF of a draft's cover letter.
package coverletterfiles

import (
	"io"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/applications"
	"app/models"
	"app/services"
	"app/support/apierror"
)

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	application, err := applications.Find(r, user, r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}
	if application.Draft == nil || application.Draft.V.CoverLetter == nil {
		return web.Fail(apierror.ErrNotFound)
	}
	letter := application.Draft.V.CoverLetter
	document, err := model.Query[models.Document]().WhereEq("user_id", user.ID).WhereEq("id", letter.DocID).First(r)
	if err != nil {
		return web.Fail(apierror.ErrNotFound)
	}
	data, err := services.From(r).Files.Get(r, document.Path)
	if err != nil {
		return web.Fail(err)
	}

	return web.StreamDownload(letter.FileName, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}
