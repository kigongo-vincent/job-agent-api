package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/tests"
)

// onboardedUser signs in a user who finished onboarding as a Go developer in
// Kampala, with the demo postings seeded and matched.
func onboardedUser(t *testing.T, with ...laraveltest.Option) (*laraveltest.Client, models.User) {
	t.Helper()
	client := tests.New(t, with...).Seed("demo-jobs")
	user, err := factories.User.Create(client.Context(), func(u *models.User) {
		u.Name = "Amina Nakato"
	})
	if err != nil {
		t.Fatal(err)
	}
	authed := client.ActingAs(&user)

	authed.PutJSON("/api/v1/onboarding/profile", map[string]any{
		"fullName": "Amina Nakato", "headline": "Backend Developer", "email": user.Email, "phone": "+256 700 000000",
		"city": "Kampala", "countryCode": "UG", "summary": "", "links": []any{}, "experience": []any{}, "education": []any{},
		"skills": []map[string]any{{"name": "Go", "years": 3}, {"name": "PostgreSQL", "years": 3}, {"name": "Docker", "years": 1}},
		"source": "manual",
	}).AssertOK()
	authed.PutJSON("/api/v1/onboarding/market", map[string]any{
		"countryCode": "UG", "city": "Kampala", "includeRemote": true, "remoteRegions": []string{"africa"},
		"timezoneOverlapHours": 4, "relocationCountries": []string{},
	}).AssertOK()
	authed.PutJSON("/api/v1/onboarding/search-profile", map[string]any{
		"name": "Go roles", "titles": []string{"Backend Engineer", "Software Engineer"}, "seniority": []string{"mid"},
		"workModes": []string{"onsite", "hybrid", "remote"}, "opportunityTypes": []string{"job"}, "salaryFloor": 4000000, "salaryCurrency": "UGX",
	}).AssertOK()
	authed.PostJSON("/api/v1/onboarding/complete", nil).AssertOK().AssertJSONPath("onboarding.completed", true)

	// ActingAs keeps the struct it's given, so act as the user as they are now...
	user, err = model.Find[models.User](client.Context(), user.ID)
	if err != nil {
		t.Fatal(err)
	}

	return client.ActingAs(&user), user
}

// linkToken returns the token in the last account link emailed.
func linkToken(t *testing.T, emails *mailtest.Fake) string {
	t.Helper()
	queued := emails.Queued[mails.AccountLink]()
	if len(queued) == 0 {
		t.Fatal("no account link was emailed")
	}
	link, err := url.Parse(queued[len(queued)-1].Mailable.Link)
	if err != nil {
		t.Fatal(err)
	}

	return link.Query().Get("token")
}
