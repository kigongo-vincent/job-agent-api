package feature_test

import (
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/support/ai"
	"app/tests"
)

func TestOpusPricing(t *testing.T) {
	// 10k input at $4/M is 40,000 micros; 2k output at $20/M is 40,000.
	if got := ai.CostMicros(ai.Usage{Model: "claude-opus-5-5", Input: 10_000, Output: 2_000}); got != 80_000 {
		t.Fatalf("cost = %d micros, want 80000", got)
	}
}

func cvUser(t *testing.T, client *laraveltest.Client) (*laraveltest.Client, models.User, *fakeParser) {
	t.Helper()
	user, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	parser := &fakeParser{resume: models.Resume{FullName: "Amina Nakato", Headline: "Backend Engineer"}}
	services.From(client.Context()).CV = parser

	return client.ActingAs(&user), user, parser
}

func upload(client *laraveltest.Client) *webtest.Response {
	return client.Upload("/api/v1/onboarding/cv", nil, webtest.File{Field: "file", Name: "cv.pdf", Content: pdf}).AssertOK()
}

func TestCVReadingIsMeteredAgainstTheUsersCap(t *testing.T) {
	client, user, parser := cvUser(t, tests.New(t, laraveltest.FakeDisk("local")))

	upload(client).AssertJSONPath("profile.headline", "Backend Engineer")
	client.AssertDatabaseHas("ai_usage", map[string]any{"user_id": user.ID, "feature": "cv_reading", "cost_micros": 80_000})
	client.GetJSON("/api/v1/ai/usage").AssertOK().AssertJSONPath("spentCents", float64(8)).AssertJSONPath("capCents", float64(300))

	// A cap of 5 cents is already used up by the first 8-cent read.
	if err := model.Update(client.Context(), &user, db.Values{"ai_cap_cents": 5}); err != nil {
		t.Fatal(err)
	}
	parser.got = nil
	upload(client)
	if parser.got != nil {
		t.Fatal("the parser ran past the user's cap")
	}
}

func TestAdminsSwitchAIOffAndSetCaps(t *testing.T) {
	base := tests.New(t, laraveltest.FakeDisk("local"))
	adminUser, err := factories.User.Create(base.Context(), func(u *models.User) { u.Role = models.RoleAdmin })
	if err != nil {
		t.Fatal(err)
	}
	admin := base.ActingAs(&adminUser)
	client, user, parser := cvUser(t, base)

	admin.PatchJSON("/api/v1/admin/ai", map[string]any{"enabled": false}).AssertOK().AssertJSONPath("settings.enabled", false)
	upload(client)
	if parser.got != nil {
		t.Fatal("the parser ran with AI switched off")
	}

	admin.PatchJSON("/api/v1/admin/ai", map[string]any{"enabled": true, "defaultCapCents": 500, "budgetCents": 10_000, "features": map[string]bool{"cv_reading": true}}).
		AssertOK().AssertJSONPath("settings.defaultCapCents", float64(500))
	admin.PatchJSON("/api/v1/admin/ai/users/"+strconv.FormatInt(user.ID, 10), map[string]any{"capCents": 0}).AssertOK()
	upload(client)
	if parser.got != nil {
		t.Fatal("the parser ran for a user whose AI is off")
	}

	admin.PatchJSON("/api/v1/admin/ai/users/"+strconv.FormatInt(user.ID, 10), map[string]any{"capCents": nil}).AssertOK()
	upload(client)
	if parser.got == nil {
		t.Fatal("the parser didn't run after the cap went back to the default")
	}
	admin.GetJSON("/api/v1/admin/ai").AssertOK().AssertJSONPath("month.calls", float64(1)).AssertJSONPath("users.0.spentMicros", float64(80_000))
}
