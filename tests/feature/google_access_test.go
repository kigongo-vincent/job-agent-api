package feature_test

import (
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/googlescopes"
	"app/tests"
)

const signedIn = "http://localhost:5173/auth/callback"

func googleProfile(email, refresh string) *social.Profile {
	return &social.Profile{
		Provider: "google", ID: "google-amina", Name: "Amina", Email: email, EmailVerified: true,
		Token: social.Token{Access: "a", Refresh: refresh, Scopes: googlescopes.For(googlescopes.All)},
	}
}

func TestOneGoogleSignInGrantsEverythingAndSkipsTheConnectStep(t *testing.T) {
	client := tests.New(t, googleEnv).FakeSocial(social.Google, googleProfile("amina@example.com", "long-lived"))
	client.Get("/api/v1/auth/google/start").AssertRedirect("https://social.fake/google/authorize")
	client.Get("/api/v1/auth/google/callback").AssertRedirect(signedIn)

	client.GetJSON("/api/v1/auth/session").AssertOK().AssertJSONPath("grants.gmailSend", true).AssertJSONPath("grants.drive", true)
	client.PutJSON("/api/v1/onboarding/autonomy", map[string]any{
		"level": "threshold", "threshold": 85, "channels": map[string]bool{"email": true, "forms": false}, "dailyCap": 5,
	}).AssertOK().AssertJSONPath("step", "done")
}

func TestSigningInFetchesAMissingRefreshTokenOnce(t *testing.T) {
	client := tests.New(t, googleEnv)
	first := client.FakeSocial(social.Google, googleProfile("amina@example.com", ""))
	first.Get("/api/v1/auth/google/start")
	first.Get("/api/v1/auth/google/callback").AssertRedirect("https://social.fake/google/authorize")

	again := first.FakeSocial(social.Google, googleProfile("amina@example.com", "long-lived"))
	again.Get("/api/v1/auth/google/callback").AssertRedirect(signedIn)

	user, err := model.Query[models.User]().WhereEq("email", "amina@example.com").First(client.Context())
	if err != nil || user.GoogleToken == nil || user.GoogleToken.Value.Refresh != "long-lived" {
		t.Fatalf("the refresh token wasn't kept: %v", err)
	}

	later := again.FakeSocial(social.Google, googleProfile("amina@example.com", ""))
	later.Get("/api/v1/auth/google/start")
	later.Get("/api/v1/auth/google/callback").AssertRedirect(signedIn)
}

func TestAccessSwitchedOffStaysOffAfterSigningIn(t *testing.T) {
	client, user := gmailUser(t)
	client.PostJSON("/api/v1/integrations/google/revoke", map[string]any{"scopes": []string{"gmailRead"}}).AssertOK()

	google := client.FakeSocial(social.Google, googleProfile(user.Email, ""))
	google.Get("/api/v1/auth/google/start")
	google.Get("/api/v1/auth/google/callback").AssertRedirect(signedIn)

	after, err := model.Find[models.User](client.Context(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if g := after.GoogleGrants.V; g.GmailRead || !g.GmailSend || !g.Drive {
		t.Fatalf("unexpected grants: %+v", g)
	}
}

func TestConnectingDriveForTheCVDoesNotSkipOnboarding(t *testing.T) {
	client, user := driveUser(t, nil)
	if err := model.Update(client.Context(), &user, db.Values{"google_grants": db.NewJSON(models.GoogleGrants{})}); err != nil {
		t.Fatal(err)
	}
	google := client.ActingAs(&user).FakeSocial(social.Google, googleProfile(user.Email, "r2"))
	google.Get("/api/v1/integrations/google/connect?scopes=drive&return=http://localhost:5173/onboarding?step=cv")
	google.Get("/api/v1/auth/google/callback").AssertRedirect("http://localhost:5173/onboarding?google=connected&step=cv")
	google.GetJSON("/api/v1/onboarding").AssertOK().AssertJSONPath("step", "cv")
}
