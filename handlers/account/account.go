package account

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

// Destroy deletes the account and everything in it, files included, then signs out.
func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	paths, err := model.Query[models.Document]().WhereEq("user_id", user.ID).Pluck[string](r, "path")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, user); err != nil {
		return web.Fail(err)
	}
	for _, path := range paths {
		if err := services.From(r).Files.Delete(r, path); err != nil {
			r.Report(err)
		}
	}
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
