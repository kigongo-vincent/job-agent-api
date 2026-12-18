// Package googletestemails sends a test email from the user's Gmail.
package googletestemails

import (
	"cmp"
	"html"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/apierror"
	"app/support/google"
)

var errNoSendGrant = apierror.New(http.StatusConflict, "grant_missing", "Turn on “Send from Gmail” first.")

type TestEmail struct {
	To *string `json:"to" transform:"lowercase"`
}

func (f *TestEmail) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.To, rule.Email, rule.Max(255)))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[TestEmail]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if !user.GoogleGrants.V.GmailSend {
		return web.Fail(errNoSendGrant)
	}

	to := cmp.Or(deref(form.To), user.Email)
	sentAt := date.Now(r).Format("Mon 2 Jan 2006, 15:04 MST")
	sent, err := google.SendMail(r, user, google.Mail{
		To:      to,
		Subject: "Njia test email",
		HTML: "<p>Hi " + html.EscapeString(user.Name) + ",</p>" +
			"<p>This is a test from Njia, sent from your own Gmail at " + sentAt + ". " +
			"If you can read it, applications by email will go out from this address.</p>" +
			"<p>No reply needed.</p>",
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Created(map[string]string{"id": sent.ID, "to": to})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
