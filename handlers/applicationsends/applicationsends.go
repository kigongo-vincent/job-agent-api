package applicationsends

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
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

	w, err := actions.WorkspaceOf(r, user)
	if err != nil {
		return web.Fail(err)
	}
	undo := time.Duration(max(w.SettingsOr().UndoMinutes, 0)) * time.Minute

	detail := "Marked as applied"
	if byEmail {
		detail = "Sending from Gmail now"
		if undo > 0 {
			detail = "Queued to send from Gmail · move it back to drafts to cancel"
		}
	}
	var sendAt *time.Time
	if byEmail {
		at := date.Now(r).Add(undo)
		sendAt = &at
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Update(ctx, &application, db.Values{
			"stage":        "submitted",
			"detail":       detail,
			"missing":      0,
			"needs":        nil,
			"updated_by":   "user",
			"submitted_at": date.Now(r),
			"send_at":      sendAt,
		}); err != nil {
			return err
		}
		if !byEmail {
			return nil
		}
		_, err := queue.Delay(undo).Dispatch(ctx, jobs.SendApplication{ApplicationID: application.ID})

		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(application)
}
