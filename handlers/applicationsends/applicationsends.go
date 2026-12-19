package applicationsends

import (
	"errors"
	"fmt"
	"net/http"

	"go.laravel.com/web"

	"app/actions"
	"app/handlers/drafts"
	"app/jobs"
	"app/models"
	"app/support/apierror"
)

var (
	errNoSendGrant = apierror.New(http.StatusConflict, "grant_missing", "Turn on “Send from Gmail” in Settings → Connections first.")
	errNoAddress   = apierror.New(http.StatusUnprocessableEntity, "incomplete", "Add the email address to send it to.")
)

// Store saves the draft's last changes and, when nothing is missing, submits
// it. Email applications go out from the user's Gmail after the undo window;
// form applications are only marked applied, since the user fills the form.
func Store(r *web.Request) *web.Response {
	application, err := drafts.Fill(r)
	if err != nil {
		return web.Fail(err)
	}
	if application.Missing > 0 {
		return web.Fail(apierror.New(http.StatusUnprocessableEntity, "incomplete", fmt.Sprintf("%s still needed before it can be sent.", *application.Needs)))
	}

	if form := application.Draft.V.Form; form != nil && (form.Status == models.FormFilling || form.Status == models.FormSending) {
		if err := actions.FormOpen(r, &application); errors.Is(err, actions.ErrFormBusy) {
			return web.Fail(err)
		}
	}

	user := models.CurrentUser(r)
	byEmail := application.Channel == "email"
	if byEmail {
		if !user.GoogleGrants.V.GmailSend {
			return web.Fail(errNoSendGrant)
		}
		if application.Draft.V.To == nil || *application.Draft.V.To == "" {
			return web.Fail(errNoAddress)
		}
	}

	if err := jobs.Submit(r, user, &application, "user"); err != nil {
		return web.Fail(err)
	}

	return web.JSON(application)
}
