package feature_test

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/support/ai"
	"app/support/cvparse"
	"app/tests"
)

type fakeParser struct {
	resume models.Resume
	err    error
	got    *cvparse.Document
}

func (f *fakeParser) Parse(_ context.Context, doc cvparse.Document) (models.Resume, ai.Usage, error) {
	f.got = &doc
	return f.resume, ai.Usage{Model: "claude-opus-5-5", Input: 10_000, Output: 2_000}, f.err
}

func TestAnUploadedCVFillsTheProfile(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("local"))
	user, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	end := "2022-12"
	parser := &fakeParser{resume: models.Resume{
		FullName: "Amina Nakato",
		Headline: "Backend Engineer",
		Phone:    "+256 700 000000",
		City:     "Kampala",
		Skills:   []models.Skill{{Name: "Go", Years: new(3)}},
		Experience: []models.Experience{
			{ID: "exp_1", Title: "Backend Engineer", Company: "Lakeside Payments", Start: "2023-01", Highlights: []string{"Built the payouts API."}},
			{ID: "exp_2", Title: "Intern", Company: "Savanna Cloud", Start: "2022-06", End: &end, Highlights: []string{}},
		},
	}}
	services.From(client.Context()).CV = parser

	client.ActingAs(&user).
		Upload("/api/v1/onboarding/cv", nil, webtest.File{Field: "file", Name: "Amina_CV.pdf", Content: pdf}).
		AssertOK().
		AssertJSONPath("step", "profile").
		AssertJSONPath("profile.source", "cv").
		AssertJSONPath("profile.fullName", "Amina Nakato").
		AssertJSONPath("profile.headline", "Backend Engineer").
		AssertJSONPath("profile.email", user.Email).
		AssertJSONPath("profile.skills.0.years", float64(3)).
		AssertJSONPath("profile.experience.0.end", nil).
		AssertJSONPath("profile.experience.1.end", "2022-12")

	if parser.got == nil || parser.got.PDF == nil {
		t.Fatal("the parser should receive the PDF itself")
	}
}

func TestACVThatCantBeParsedStillMovesOnboardingOn(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("local"))
	user, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	services.From(client.Context()).CV = &fakeParser{err: errors.New("the model is down")}

	client.ActingAs(&user).
		Upload("/api/v1/onboarding/cv", nil, webtest.File{Field: "file", Name: "cv.pdf", Content: pdf}).
		AssertOK().
		AssertJSONPath("step", "profile").
		AssertJSONPath("profile.source", "cv").
		AssertJSONPath("profile.fullName", user.Name).
		AssertJSONPath("profile.email", user.Email)
	client.AssertDatabaseHas("documents", map[string]any{"user_id": user.ID, "kind": "cv"})
}

func TestFinishedUsersCantReplaceTheirOnboardingCV(t *testing.T) {
	client, user := onboardedUser(t, laraveltest.FakeDisk("local"))
	parser := &fakeParser{}
	services.From(client.Context()).CV = parser

	client.Upload("/api/v1/onboarding/cv", nil, webtest.File{Field: "file", Name: "cv.pdf", Content: pdf}).
		AssertStatus(409).
		AssertJSONPath("error.code", "onboarding_finished")
	if parser.got != nil {
		t.Fatal("a refused upload shouldn't be parsed")
	}
	client.AssertDatabaseMissing("documents", map[string]any{"user_id": user.ID, "kind": "cv"})
}

func TestReadingTheCVAgainFillsGapsWithoutSaving(t *testing.T) {
	client, _ := onboardedUser(t, laraveltest.FakeDisk("local"))
	client.PostJSON("/api/v1/profile/cv-reading", nil).AssertConflict().AssertJSONPath("error.code", "no_cv")

	before := client.GetJSON("/api/v1/profile").AssertOK().JSON[models.Resume]()
	client.Upload("/api/v1/documents", map[string][]string{"kind": {"cv"}}, webtest.File{Field: "file", Name: "cv.pdf", Content: pdf}).AssertCreated()
	parser := &fakeParser{resume: models.Resume{
		FullName: "SOMEONE ELSE", City: "Entebbe", Skills: []models.Skill{{Name: "Django"}},
		Experience: []models.Experience{{ID: "exp_1", Title: "Full stack developer", Company: "Tek Juice", Start: "2024-11"}},
	}}
	services.From(client.Context()).CV = parser

	client.PostJSON("/api/v1/profile/cv-reading", nil).AssertOK().
		AssertJSONPath("fullName", before.FullName).
		AssertJSONPath("city", "Entebbe").
		AssertJSONPath("experience.0.company", "Tek Juice").
		AssertJSONCount("skills", 1+len(before.Skills))
	client.GetJSON("/api/v1/profile").AssertOK().AssertJSONPath("city", before.City)

	parser.err = errors.New("cut off")
	client.PostJSON("/api/v1/profile/cv-reading", nil).AssertStatus(502).AssertJSONPath("error.code", "cv_failed")
}
