package feature_test

import (
	"context"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/services"
	"app/support/ai"
	"app/support/jobsearch"
)

type fakeFinder struct {
	got   *jobsearch.Brief
	found []jobsearch.Found
}

func (f *fakeFinder) Find(_ context.Context, brief jobsearch.Brief) ([]jobsearch.Found, ai.Usage, error) {
	f.got = &brief
	return f.found, ai.Usage{Model: "claude-opus-5-5", Input: 10_000, Output: 2_000, WebSearches: 3}, nil
}

func TestTheWebJobSearchAddsNewJobsWithinTheCap(t *testing.T) {
	client, user := onboardedUser(t)
	finder := &fakeFinder{found: []jobsearch.Found{
		{Title: "Backend Engineer", Company: "Acme Fintech", Location: "Kampala", WorkMode: "hybrid", URL: "https://acme.example/careers/backend", Posted: "2026-12-17", Summary: "Build payment APIs in Go."},
		// Already on the board from another source.
		{Title: "Backend Engineer (Go)", Company: "Lakeside Payments", WorkMode: "onsite", URL: "https://elsewhere.example/lakeside-backend"},
	}}
	services.From(client.Context()).JobSearch = finder

	client.PostJSON("/api/v1/jobs/web-search", nil).AssertStatus(202)

	if finder.got == nil || finder.got.Titles[0] != "Backend Engineer" || finder.got.CountryCode != "UG" || finder.got.City != "Kampala" {
		t.Fatalf("brief = %+v", finder.got)
	}
	client.AssertDatabaseHas("job_postings", map[string]any{"source": "AI web search", "title": "Backend Engineer", "work_mode": "hybrid", "apply_url": "https://acme.example/careers/backend"})
	client.AssertDatabaseMissing("job_postings", map[string]any{"apply_url": "https://elsewhere.example/lakeside-backend"})
	// 10k input + 2k output on Opus is 80,000 micros; three searches add 30,000.
	client.AssertDatabaseHas("ai_usage", map[string]any{"user_id": user.ID, "feature": "job_search", "cost_micros": 110_000})
	client.GetJSON("/api/v1/agent/activities").AssertOK().
		AssertJSONPath("0.title", "Searching the web for jobs").
		AssertJSONPath("0.status", "done").
		AssertJSONPath("0.steps.2.text", "Read 2 postings; keeping the ones that are new")

	if err := model.Update(client.Context(), &user, db.Values{"ai_cap_cents": 10}); err != nil {
		t.Fatal(err)
	}
	finder.got = nil
	client.PostJSON("/api/v1/jobs/web-search", nil).AssertStatus(429).AssertJSONPath("error.code", "ai_cap_reached")
	if finder.got != nil {
		t.Fatal("the search ran past the user's cap")
	}
}

func TestWebSearchesComeDueEveryFewDays(t *testing.T) {
	client, user := onboardedUser(t)
	services.From(client.Context()).JobSearch = &fakeFinder{}
	ctx := client.Context()

	due, err := actions.DueWebSearches(ctx)
	if err != nil || len(due) != 1 || due[0] != user.ID {
		t.Fatalf("due = %v, err = %v", due, err)
	}
	if _, err := actions.SearchJobsWithAI(ctx, &user); err != nil {
		t.Fatal(err)
	}
	if due, _ := actions.DueWebSearches(ctx); len(due) != 0 {
		t.Fatalf("due again straight after a search: %v", due)
	}
	if _, err := db.Table("ai_settings").WhereEq("id", 1).Update(ctx, db.Values{"features": db.NewJSON(map[string]bool{"job_search": false})}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("agent_activities").Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if due, _ := actions.DueWebSearches(ctx); len(due) != 0 {
		t.Fatalf("due while the feature is off: %v", due)
	}
}

func TestParsingKeepsOnlyLinkedPostings(t *testing.T) {
	found, err := jobsearch.Parse("Here you go:\n```json\n" + `[
		{"title":"Go Developer","company":"Acme","url":"https://acme.example/jobs/1","workMode":"Remote"},
		{"title":"Go Developer","company":"Acme","url":"https://acme.example/jobs/1"},
		{"title":"No link","company":"Acme","url":""},
		{"title":"Bad scheme","company":"Acme","url":"javascript:alert(1)"},
		{"title":"","company":"Acme","url":"https://acme.example/jobs/2"}
	]` + "\n```")
	if err != nil || len(found) != 1 || found[0].WorkMode != "remote" {
		t.Fatalf("found = %+v, err = %v", found, err)
	}
}
