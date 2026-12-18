package documentrestores

import (
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/documents"
	"app/models"
)

// Store takes a document out of the bin. Restoring a replaced CV, cover
// letter, or ID swaps it back in for the current one.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	document, err := documents.Find(r, user, r.PathValue("document"))
	if err != nil {
		return web.Fail(err)
	}

	if !document.Hidden && slices.Contains(models.SingleDocumentKinds, document.Kind) {
		if err := documents.Retire(r, user, document.Kind, document.ID); err != nil {
			return web.Fail(err)
		}
	}
	if err := model.Update(r, &document, db.Values{"deleted_at": nil}); err != nil {
		return web.Fail(err)
	}
	if err := actions.RefreshDrafts(r, user); err != nil {
		return web.Fail(err)
	}

	return web.JSON(document)
}
