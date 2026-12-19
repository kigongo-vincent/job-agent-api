package feature_test

import (
	"encoding/json"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"

	"app/actions"
	"app/support/fit"
	"app/support/jobfeeds"
	"app/support/markets"
)

func TestAQuantitySurveyorDoesNotSeeSoftwareJobs(t *testing.T) {
	client, _ := onboardedUser(t)
	client.PutJSON("/api/v1/preferences", map[string]any{
		"search": map[string]any{"name": "QS", "titles": []string{"Quantity Surveyor"}, "seniority": []string{"mid"}, "workModes": []string{"onsite", "hybrid", "remote"}, "opportunityTypes": []string{"job"}, "salaryCurrency": "UGX"},
		"market": map[string]any{"countryCode": "UG", "city": "Kampala", "includeRemote": true, "remoteRegions": []string{"africa"}, "relocationCountries": []string{}},
	}).AssertOK()

	for _, job := range client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]().Items {
		if job.Title != "Graduate Trainee: Technology" {
			t.Errorf("a quantity surveyor is shown %q", job.Title)
		}
	}
	if found := client.GetJSON("/api/v1/jobs?limit=50&q=backend").AssertOK().JSON[jobsPage]().Items; len(found) == 0 {
		t.Error("searching for other work finds nothing")
	}
}

func TestEngineeringOutsideSoftwareIsItsOwnWork(t *testing.T) {
	for _, pair := range [][2]string{{"Software Engineer", "Site Engineer"}, {"Backend Developer", "Quantity Surveyor"}, {"Software Engineer", "Cost Engineer"}} {
		if s := fit.SameRole(pair[0], pair[1]); s >= .35 {
			t.Errorf("%q counts as %q: %.2f", pair[0], pair[1], s)
		}
	}
	for _, title := range []string{"Senior Quantity Surveyor", "Cost Estimator", "Assistant QS"} {
		if s := fit.SameRole(title, "Quantity Surveyor"); s < .95 {
			t.Errorf("%q scores %.2f for a quantity surveyor", title, s)
		}
	}
	for _, q := range []string{"Quantity Surveyor", "Site Engineer", "Nurse"} {
		if got := markets.SuggestRoles(q).Titles; len(got) == 0 || strings.Contains(strings.Join(got, " "), "Software") {
			t.Errorf("suggestions for %q = %v", q, got)
		}
	}
}

func TestBoardsAreReadForTheRolesWanted(t *testing.T) {
	client, _ := onboardedUser(t)
	fake := httpclienttest.New(client).
		Respond("www.brightermonday.co.ug/*", httpclienttest.Text("")).
		Respond("www.greatugandajobs.com/*", httpclienttest.Text("")).
		Respond("theugandanjobline.com/*", httpclienttest.Text("<rss><channel></channel></rss>"))
	ctx := client.Context()
	read := func(url string) bool {
		for _, r := range fake.Sent() {
			if r.URL == url {
				return true
			}
		}
		return false
	}
	visit := func() *jobfeeds.Visit { return &jobfeeds.Visit{Terms: []string{"Quantity Surveyor"}} }
	for _, feed := range []jobfeeds.Feed{jobfeeds.BrighterMonday, jobfeeds.GreatUgandaJobs, jobfeeds.UgandanJobline} {
		if _, err := feed(ctx, visit()); err != nil {
			t.Fatal(err)
		}
	}
	for _, url := range []string{
		"https://www.brightermonday.co.ug/jobs/building-architecture",
		"https://www.greatugandajobs.com/job-categories/newest-jobs/category-construction-jobs-in-uganda-14",
		"https://theugandanjobline.com/feed",
	} {
		if !read(url) {
			t.Errorf("%s wasn't read for a quantity surveyor", url)
		}
	}
	if read("https://www.brightermonday.co.ug/jobs/software-data") {
		t.Error("the software category was read for a quantity surveyor")
	}
}

func TestTheWebSearchRunsOnGroq(t *testing.T) {
	client, user := onboardedUser(t)
	ctx := client.Context()
	if _, err := actions.AISettingsOf(ctx); err != nil {
		t.Fatal(err)
	}
	if err := actions.SaveSecret(ctx, actions.SecretAIKey, "gsk_test"); err != nil {
		t.Fatal(err)
	}
	link := func(url string) {
		t.Helper()
		if _, err := db.Table("ai_settings").WhereEq("id", 1).Update(ctx, db.Values{"provider": "openai", "base_url": url, "model": "openai/gpt-oss-120b"}); err != nil {
			t.Fatal(err)
		}
	}
	link("https://api.groq.com/openai/v1")
	fake := httpclienttest.New(client).Respond("api.groq.com/*", httpclienttest.JSON(map[string]any{
		"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]any{"content": `[{"title":"Platform Engineer","company":"Acme【1†L2-L3】","location":"Kampala","workMode":"hybrid","url":"https://acme.example/jobs/9","summary":"Go services"}]`}}},
		"usage":   map[string]any{"prompt_tokens": 1000, "completion_tokens": 200},
	}))

	if added, err := actions.SearchJobsWithAI(ctx, &user); err != nil || added != 1 {
		t.Fatalf("added = %d, err = %v", added, err)
	}
	client.AssertDatabaseHas("companies", map[string]any{"name": "Acme"})
	client.AssertDatabaseHas("ai_usage", map[string]any{"user_id": user.ID, "feature": "job_search"})
	requests := fake.Sent()
	if len(requests) != 1 {
		t.Fatalf("%d requests", len(requests))
	}
	var sent struct {
		Tools []struct{ Type string }
	}
	if err := json.Unmarshal(requests[0].Body, &sent); err != nil || len(sent.Tools) != 1 || sent.Tools[0].Type != "browser_search" {
		t.Fatalf("sent = %s, err = %v", requests[0].Body, err)
	}

	// A link that can't search isn't asked to, and nobody is told to get a key.
	if _, err := db.Table("agent_activities").Delete(ctx); err != nil {
		t.Fatal(err)
	}
	link("https://api.together.xyz/v1")
	if due, err := actions.DueWebSearches(ctx); err != nil || len(due) != 0 {
		t.Fatalf("due = %v, err = %v", due, err)
	}
}
