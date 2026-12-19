// Package documentfiles downloads the user's documents.
package documentfiles

import (
	"io"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/apierror"
)

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	document, err := model.Query[models.Document]().
		WhereEq("user_id", user.ID).
		WhereEq("id", r.PathValue("document")).
		WhereNull("deleted_at").
		First(r)
	if err != nil {
		return web.Fail(apierror.ErrNotFound)
	}
	data, err := services.From(r).Files.Get(r, document.Path)
	if err != nil {
		return web.Fail(err)
	}

	return web.StreamDownload(document.FileName, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}
