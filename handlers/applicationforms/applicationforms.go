// Package applicationforms has the agent fill in an employer's web form.
package applicationforms

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/applications"
	"app/handlers/drafts"
	"app/jobs"
	"app/models"
	"app/services"
	"app/support/apierror"
)

// Store saves the draft's last changes, then starts on the form. A form that
// hasn't been read yet is only read, so the user sees the answers before
// anything is sent.
func Store(r *web.Request) *web.Response {
	application, err := drafts.Fill(r)
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if err := actions.FormOpen(r, &application); err != nil {
		return web.Fail(err)
	}
	form := application.Draft.V.Form
	send := form != nil && (form.Status == models.FormReady || form.Status == models.FormNeedsYou)
	if send && application.Missing > 0 {
		return web.Fail(apierror.New(http.StatusUnprocessableEntity, "incomplete", fmt.Sprintf("%s still needed before it can be sent.", *application.Needs)))
	}

	status := map[bool]string{true: models.FormFilling, false: models.FormReading}[send]
	changed, err := actions.ChangeForm(r, user, application.ID, func(ctx context.Context, a *models.Application, draft *models.Draft) (db.Values, error) {
		if err := actions.FormOpen(ctx, a); err != nil {
			return nil, err
		}
		draft.Form.Status, draft.Form.Reason = status, ""
		return nil, nil
	})
	if err != nil {
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, jobs.FillForm{ApplicationID: application.ID, Send: send}); err != nil {
		return web.Fail(err)
	}

	return web.JSON(changed)
}

// Show is the picture of the employer's page after applying.
func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	application, err := applications.Find(r, user, r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}
	if application.Draft == nil || application.Draft.V.Form == nil || application.Draft.V.Form.PictureID == nil {
		return web.Fail(apierror.ErrNotFound)
	}
	document, err := model.Query[models.Document]().WhereEq("user_id", user.ID).WhereEq("id", *application.Draft.V.Form.PictureID).First(r)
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
