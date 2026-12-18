package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/tests"
)

var pdf = []byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF\n")

func TestOnboardingResumesWhereTheUserLeftOff(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("local"))
	user, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	authed := client.ActingAs(&user)

	authed.GetJSON("/api/v1/onboarding").
		AssertOK().
		AssertJSONPath("step", "cv").
		AssertJSONCount("completed", 0)

	authed.Upload("/api/v1/onboarding/cv", nil, webtest.File{Field: "file", Name: "Amina_CV.pdf", Content: pdf}).
		AssertOK().
		AssertJSONPath("step", "profile").
		AssertJSONPath("profile.source", "cv").
		AssertJSONPath("profile.email", user.Email)
	authed.AssertDatabaseHas("documents", map[string]any{"user_id": user.ID, "kind": "cv", "file_name": "Amina_CV.pdf"})

	authed.PutJSON("/api/v1/onboarding/autonomy", map[string]any{
		"level": "threshold", "threshold": 85, "channels": map[string]bool{"email": true, "forms": false}, "dailyCap": 5,
	}).AssertOK().AssertJSONPath("autonomy.threshold", float64(85))

	authed.GetJSON("/api/v1/onboarding").AssertOK().AssertJSONPath("autonomy.level", "threshold")
}

func TestNonPDFsAreRefusedAsCVs(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("local"))
	user, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&user).
		Upload("/api/v1/onboarding/cv", nil, webtest.File{Field: "file", Name: "cv.pdf", Content: []byte("just some text")}).
		AssertStatus(422).
		AssertJSONPath("error.code", "invalid")
}

func TestFinishingOnboardingMatchesJobsAndLocksTheWizard(t *testing.T) {
	client, _ := onboardedUser(t)

	client.GetJSON("/api/v1/auth/session").AssertOK().AssertJSONPath("onboarding.completed", true)
	client.GetJSON("/api/v1/jobs").
		AssertOK().
		AssertJSONPathWhere("items.0.score", func(score float64) bool { return score >= 70 }).
		AssertJSONPath("items.0.title", "Backend Engineer (Go)")

	client.PutJSON("/api/v1/onboarding/market", map[string]any{"countryCode": "KE"}).
		AssertStatus(409).
		AssertJSONPath("error.code", "onboarding_finished")
}

func TestMarketDetectionPrefersTheBrowserTimezoneWithoutACV(t *testing.T) {
	client := tests.New(t)
	user, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&user).GetJSON("/api/v1/markets/detect?tz=Africa/Nairobi&locale=en-GB").
		AssertOK().
		AssertJSONPath("country.code", "KE").
		AssertJSONPath("city", "Nairobi")
}
