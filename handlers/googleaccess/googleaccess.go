// Package googleaccess grants and revokes the Google scopes the agent uses.
package googleaccess

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/apierror"
	"app/support/googlescopes"
)

var errGoogleNotConfigured = apierror.New(http.StatusServiceUnavailable, "google_not_configured", "Google isn't set up on this server yet.")

type Grants struct {
	Scopes   []string `json:"scopes"`
	ReturnTo string   `json:"returnTo"`
}

func (f *Grants) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Scopes, rule.Required, rule.Each(rule.In("gmailSend", "gmailRead", "calendar", "drive"))),
		rule.Field(&f.ReturnTo, rule.Max(2048)),
	)
}

// Store asks for more Google scopes. When the user already has them it answers
// at once; otherwise it returns the URL that sends them to Google's consent screen.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Grants]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	workspace, err := actions.WorkspaceOf(r, user)
	if err != nil {
		return web.Fail(err)
	}

	if hasAll(user.GoogleGrants.V, form.Scopes) {
		if user.OnboardedAt == nil && workspace.OnboardingStep == "connect" {
			workspace.Advance("connect")
			if err := model.Save(r, workspace); err != nil {
				return web.Fail(err)
			}
		}

		return web.JSON(map[string]any{"redirectUrl": nil, "grants": user.GoogleGrants.V, "state": actions.OnboardingStateOf(workspace)})
	}

	if config.From(r).Social.Google == nil {
		return web.Fail(errGoogleNotConfigured)
	}

	query := url.Values{"scopes": {strings.Join(form.Scopes, ",")}, "return": {form.ReturnTo}}
	redirect := origin(r) + "/api/v1/integrations/google/connect?" + query.Encode()

	return web.JSON(map[string]any{"redirectUrl": redirect, "grants": user.GoogleGrants.V, "state": actions.OnboardingStateOf(workspace)})
}

// Destroy stops the agent using the named scopes. Google can only revoke a
// whole token, so the token itself is revoked once no scope is left in use.
func Destroy(r *web.Request) *web.Response {
	form, err := r.Validate[Grants]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	grants := googlescopes.Without(user.GoogleGrants.V, form.Scopes)
	off := slices.Clone(user.GoogleOff.V)
	for _, scope := range form.Scopes {
		if !slices.Contains(off, scope) {
			off = append(off, scope)
		}
	}

	values := db.Values{"google_grants": db.NewJSON(grants), "google_off": db.NewJSON(off)}
	if !grants.Any() && user.GoogleToken != nil {
		revoke(r, user.GoogleToken)
		values["google_token"] = nil
	}
	if err := model.Update(r, user, values); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"grants": grants})
}

func revoke(r *web.Request, token *crypt.Encrypted[social.Token]) {
	secret := cmp.Or(token.Value.Refresh, token.Value.Access)
	_, err := httpclient.Form(url.Values{"token": {secret}}).Post(r, "https://oauth2.googleapis.com/revoke")
	if err != nil {
		r.Report(err)
	}
}

func hasAll(grants models.GoogleGrants, scopes []string) bool {
	return !slices.ContainsFunc(scopes, func(scope string) bool {
		return (scope == "gmailSend" && !grants.GmailSend) || (scope == "gmailRead" && !grants.GmailRead) || (scope == "calendar" && !grants.Calendar) || (scope == "drive" && !grants.Drive)
	})
}

// origin is the scheme and host the browser used, so the consent link goes
// through the same origin (and proxy) that holds the session cookie.
func origin(r *web.Request) string {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}

	return scheme + "://" + r.Host
}
