// Package cvreadings reads the user's saved CV again, for when the first try
// failed or they replaced the file.
package cvreadings

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
	"app/support/apierror"
)

var errNoCV = apierror.New(http.StatusConflict, "no_cv", "Add your CV in Documents first.")

// Store answers with the profile as the CV would fill it. It saves nothing:
// the user checks the result and saves it themselves.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	document, err := model.Query[models.Document]().
		WhereEq("user_id", user.ID).
		WhereEq("kind", "cv").
		WhereNull("deleted_at").
		OrderByDesc("created_at").
		First(r)
	if db.IsNotFound(err) {
		return web.Fail(errNoCV)
	}
	if err != nil {
		return web.Fail(err)
	}
	data, err := services.From(r).Files.Get(r, document.Path)
	if err != nil {
		return web.Fail(err)
	}
	workspace, err := actions.WorkspaceOf(r, user)
	if err != nil {
		return web.Fail(err)
	}
	read, err := actions.ParseCV(r, user, document.FileName, data)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(actions.MergeResume(workspace.ResumeOr(user), read))
}
