package interviews

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/prep"
	"app/models"
	"app/support/apierror"
)

func Destroy(r *web.Request) *web.Response {
	deleted, err := model.Query[models.Interview]().
		WhereEq("user_id", models.CurrentUser(r).ID).
		WhereEq("id", r.PathValue("interview")).
		Delete(r)
	if err != nil {
		return web.Fail(err)
	}
	if deleted == 0 {
		return web.Fail(apierror.ErrNotFound)
	}

	return prep.Respond(r)
}
