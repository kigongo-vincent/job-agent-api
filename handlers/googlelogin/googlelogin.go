// Package googlelogin signs users in with Google, asking for everything the
// agent uses on the same screen, and lets them grant more later. Every trip
// through Google shares one callback.
package googlelogin

import (
	"cmp"
	"context"
	"errors"
	"go.laravel.com/config"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
	"app/support/googlescopes"
)

const (
	intentKey = "google.intent"
	scopesKey = "google.scopes"
	returnKey = "google.return"
	connect   = "connect"
	renew     = "renew"
)

// Redirect starts signing in with Google. redirect_uri is where the web app
// wants the user to land afterwards.
func Redirect(r *web.Request) *web.Response {
	if config.From(r).Social.Google == nil {
		return web.Redirect(withQuery(services.From(r).FrontendURL+"/sign-in", "google", "unavailable"))
	}
	r.Session().Put(intentKey, "login")
	r.Session().Put(returnKey, safeReturn(r, r.URL.Query().Get("redirect_uri"), "/auth/callback"))

	// Google only shows its consent screen for scopes it hasn't granted Njia
	// before, so returning users just pick their account.
	return social.RedirectWith(r, social.Google, social.Options{
		Scopes: googlescopes.For(googlescopes.All),
		Params: url.Values{
			"prompt":                 {"select_account"},
			"access_type":            {"offline"},
			"include_granted_scopes": {"true"},
		},
	})
}

// Connect asks Google for the scopes the agent needs, keeping earlier grants.
func Connect(r *web.Request) *web.Response {
	if models.CurrentUser(r) == nil {
		return web.Redirect(services.From(r).FrontendURL + "/sign-in")
	}
	if config.From(r).Social.Google == nil {
		return web.Redirect(withQuery(safeReturn(r, r.URL.Query().Get("return"), "/settings"), "google", "unavailable"))
	}

	r.Session().Put(intentKey, connect)
	r.Session().Put(scopesKey, r.URL.Query().Get("scopes"))
	r.Session().Put(returnKey, safeReturn(r, r.URL.Query().Get("return"), "/settings"))

	return social.RedirectWith(r, social.Google, social.Options{
		Scopes: googlescopes.For(strings.Split(r.URL.Query().Get("scopes"), ",")),
		Params: url.Values{"access_type": {"offline"}, "include_granted_scopes": {"true"}, "prompt": {"consent select_account"}},
	})
}

func Callback(r *web.Request) *web.Response {
	intent, _ := r.Session().Pull[string](intentKey)
	back, _ := r.Session().Pull[string](returnKey)
	back = cmp.Or(back, services.From(r).FrontendURL+"/auth/callback")

	profile, err := social.User(r, social.Google)
	if errors.Is(err, social.ErrDenied) && intent == renew {
		return web.Redirect(back)
	}
	if errors.Is(err, social.ErrDenied) {
		return web.Redirect(withQuery(back, "google", "denied"))
	}
	if err != nil {
		return web.Fail(err)
	}

	asked, _ := r.Session().Pull[string](scopesKey)
	if intent == renew {
		if user := models.CurrentUser(r); user != nil {
			if err := keepToken(r, user, profile.Token); err != nil {
				return web.Fail(err)
			}
		}
		return web.Redirect(back)
	}
	if intent == connect {
		user := models.CurrentUser(r)
		if user == nil {
			return web.Redirect(services.From(r).FrontendURL + "/sign-in")
		}
		if err := storeToken(r, user, profile.Token, strings.Split(asked, ",")); err != nil {
			return web.Fail(err)
		}
		if err := advanceOnboarding(r, user); err != nil {
			return web.Fail(err)
		}

		// Google lets people untick scopes on its consent screen; say so rather
		// than report a connection that can't send or read mail.
		if !grantsAll(profile.Token.Scopes, strings.Split(asked, ",")) {
			return web.Redirect(withQuery(back, "google", "partial"))
		}
		return web.Redirect(withQuery(back, "google", "connected"))
	}

	user, err := findOrCreateUser(r, profile)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Redirect(services.From(r).FrontendURL + "/sign-in?google=unverified")
	}
	if user.IsSuspended() {
		return web.Redirect(services.From(r).FrontendURL + "/sign-in?google=suspended")
	}
	if err := keepToken(r, user, profile.Token); err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, user, true); err != nil {
		return web.Fail(err)
	}
	if user.GoogleGrants.V.Any() && (user.GoogleToken == nil || user.GoogleToken.Value.Refresh == "") {
		return renewAccess(r, user, back)
	}

	return web.Redirect(back)
}

// renewAccess sends the user back to Google once for a refresh token, which it
// only issues on consent. Without one, access granted before this account
// existed here would stop working within the hour.
func renewAccess(r *web.Request, user *models.User, back string) *web.Response {
	r.Session().Put(intentKey, renew)
	r.Session().Put(returnKey, back)

	return social.RedirectWith(r, social.Google, social.Options{
		Scopes: googlescopes.For(googlescopes.Names(user.GoogleGrants.V)),
		Params: url.Values{"access_type": {"offline"}, "include_granted_scopes": {"true"}, "prompt": {"consent"}, "login_hint": {user.Email}},
	})
}

// findOrCreateUser finds the user by their Google ID, then by verified email.
// Linking an unverified local account drops its password, so whoever set it
// can't keep using it once the real owner signs in with Google.
func findOrCreateUser(ctx context.Context, profile *social.Profile) (*models.User, error) {
	linked, err := model.Query[models.User]().
		WhereEq("provider", profile.Provider).
		WhereEq("provider_id", profile.ID).
		First(ctx)
	if err == nil {
		return &linked, nil
	}
	if !db.IsNotFound(err) {
		return nil, err
	}

	email := strings.ToLower(profile.VerifiedEmail())
	if email == "" {
		return nil, nil
	}
	avatar := profile.Avatar

	user, err := model.Query[models.User]().WhereEq("email", email).First(ctx)
	if db.IsNotFound(err) {
		now := date.Now(ctx)
		user = models.User{
			Name:            cmp.Or(profile.Name, email),
			Email:           email,
			EmailVerifiedAt: &now,
			AvatarURL:       &avatar,
			Provider:        &profile.Provider,
			ProviderID:      &profile.ID,
		}

		return &user, model.Create(ctx, &user)
	}
	if err != nil {
		return nil, err
	}

	values := db.Values{"provider": profile.Provider, "provider_id": profile.ID}
	if !user.IsActivated() {
		values["password"] = nil
		values["email_verified_at"] = date.Now(ctx)
	}
	if user.AvatarURL == nil && avatar != "" {
		values["avatar_url"] = avatar
	}

	return &user, model.Update(ctx, &user, values)
}

// storeToken keeps the newest access token, the refresh token Google sent last
// (it only sends one on consent), and which agent scopes are now granted.
// Scopes the user switched off in Njia stay off unless they're in turnedOn.
func storeToken(ctx context.Context, user *models.User, token social.Token, turnedOn []string) error {
	off := slices.DeleteFunc(slices.Clone(user.GoogleOff.V), func(name string) bool { return slices.Contains(turnedOn, name) })
	if token.Refresh == "" && user.GoogleToken != nil {
		token.Refresh = user.GoogleToken.Value.Refresh
	}

	return model.Update(ctx, user, db.Values{
		"google_token":  crypt.NewEncrypted(token),
		"google_grants": db.NewJSON(googlescopes.Without(googlescopes.Grants(token.Scopes), off)),
		"google_off":    db.NewJSON(off),
	})
}

// keepToken stores a sign-in token only when it carries at least the access
// already granted. Google can hand sign-in a token without the agent's scopes,
// and storing it would quietly switch Gmail, Calendar and Drive off.
func keepToken(ctx context.Context, user *models.User, token social.Token) error {
	if user.GoogleToken != nil && !covers(googlescopes.Without(googlescopes.Grants(token.Scopes), user.GoogleOff.V), user.GoogleGrants.V) {
		return nil
	}

	return storeToken(ctx, user, token, nil)
}

func covers(have, had models.GoogleGrants) bool {
	return (have.GmailSend || !had.GmailSend) && (have.GmailRead || !had.GmailRead) &&
		(have.Calendar || !had.Calendar) && (have.Drive || !had.Drive)
}

// advanceOnboarding moves a user who connected Google past onboarding's connect
// step. Connecting Drive earlier, to pick a CV, doesn't skip the steps between.
func advanceOnboarding(ctx context.Context, user *models.User) error {
	workspace, err := actions.WorkspaceOf(ctx, user)
	if err != nil || user.OnboardedAt != nil {
		return err
	}
	if workspace.OnboardingStep != "connect" {
		return nil
	}
	workspace.Advance("connect")

	return model.Save(ctx, workspace)
}

// safeReturn accepts only URLs on the web app's own origin, so the callback
// can't be used to bounce users to another site.
func safeReturn(r *web.Request, requested, fallbackPath string) string {
	frontend := services.From(r).FrontendURL
	if requested == frontend || strings.HasPrefix(requested, frontend+"/") {
		return requested
	}

	return frontend + fallbackPath
}

func withQuery(link, key, value string) string {
	parsed, err := url.Parse(link)
	if err != nil {
		return link
	}
	query := parsed.Query()
	query.Set(key, value)
	parsed.RawQuery = query.Encode()

	return parsed.String()
}

func grantsAll(granted, asked []string) bool {
	for _, scope := range googlescopes.For(asked) {
		if !slices.Contains(granted, scope) {
			return false
		}
	}
	return true
}
