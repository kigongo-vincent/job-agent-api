package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
	"app/support/jobfeeds"
)

func TestEmployersOwnListsLinkToTheForm(t *testing.T) {
	client, _ := onboardedUser(t)
	httpclienttest.New(client).
		Respond("boards-api.greenhouse.io/v1/boards/canonical/*", httpclienttest.JSON(map[string]any{"jobs": []any{
			map[string]any{"id": 1, "title": "Go Engineer ", "absolute_url": "https://job-boards.greenhouse.io/canonical/jobs/1", "content": "&lt;p&gt;Build things&lt;/p&gt;", "updated_at": "2026-12-01T10:00:00-05:00", "location": map[string]any{"name": "Home based - EMEA; Home based - APAC"}},
			map[string]any{"id": 2, "title": "Office Manager", "absolute_url": "https://job-boards.greenhouse.io/canonical/jobs/2", "location": map[string]any{"name": "Taipei, Taiwan"}},
		}})).
		Respond("boards-api.greenhouse.io/v1/boards/oneacrefund/*", httpclienttest.JSON(map[string]any{"jobs": []any{
			map[string]any{"id": 3, "title": "Field Manager", "absolute_url": "https://oneacrefund.org/vacancies/?gh_jid=3", "location": map[string]any{"name": "Jinja, Uganda"}},
		}})).
		Respond("boards-api.greenhouse.io/*", httpclienttest.JSON(map[string]any{"jobs": []any{}})).
		Respond("api.lever.co/v0/postings/toptal*", httpclienttest.JSON([]any{map[string]any{
			"id": "a", "text": "React Developer", "applyUrl": "https://jobs.lever.co/toptal/a/apply", "workplaceType": "remote", "createdAt": 1797566142000,
			"description": "<p>Join us</p>", "lists": []any{map[string]any{"text": "Requirements", "content": "<li>React</li>"}},
			"categories": map[string]any{"location": "Anywhere", "allLocations": []string{"Anywhere", "Global Remote"}},
		}})).
		Respond("api.lever.co/*", httpclienttest.JSON([]any{})).
		Respond("api.ashbyhq.com/posting-api/job-board/supabase", httpclienttest.JSON(map[string]any{"jobs": []any{
			map[string]any{"id": "b", "title": "Backend Engineer", "location": "Remote", "isRemote": true, "isListed": true, "applyUrl": "https://jobs.ashbyhq.com/supabase/b/application", "publishedAt": "2026-12-01T10:00:00.000+00:00", "secondaryLocations": []any{map[string]any{"location": "EMEA"}}},
			map[string]any{"id": "d", "title": "Data Engineer", "location": "Remote", "isRemote": true, "applyUrl": "https://jobs.ashbyhq.com/supabase/d/application"},
			map[string]any{"id": "c", "title": "Hidden Engineer", "location": "Remote", "isRemote": true, "isListed": false},
		}})).
		Respond("api.ashbyhq.com/*", httpclienttest.JSON(map[string]any{"jobs": []any{}}))
	ctx := client.Context()

	gh, err := jobfeeds.Greenhouse(ctx, &jobfeeds.Visit{})
	if err != nil || len(gh) != 2 {
		t.Fatalf("greenhouse=%+v err=%v", gh, err)
	}
	if j := gh[0]; j.Title != "Go Engineer" || j.Company != "Canonical" || j.WorkMode != "remote" || j.Location != "Remote · Home based - EMEA, Home based - APAC" || j.Body != "<p>Build things</p>" || j.PostedAt.IsZero() {
		t.Errorf("greenhouse=%+v", j)
	}
	if j := gh[1]; j.WorkMode != "onsite" || j.Location != "Jinja, Uganda" {
		t.Errorf("a job in Uganda is wanted: %+v", j)
	}
	lv, err := jobfeeds.Lever(ctx, &jobfeeds.Visit{})
	if err != nil || len(lv) != 1 || lv[0].URL != "https://jobs.lever.co/toptal/a/apply" || lv[0].Location != "Remote · Anywhere, Global Remote" || lv[0].Body != "<p>Join us</p><h3>Requirements</h3><ul><li>React</li></ul>" {
		t.Fatalf("lever=%+v err=%v", lv, err)
	}
	as, err := jobfeeds.Ashby(ctx, &jobfeeds.Visit{})
	if err != nil || len(as) != 2 || as[1].Location != "Remote" || as[0].URL != "https://jobs.ashbyhq.com/supabase/b/application" || as[0].Location != "Remote · EMEA" {
		t.Fatalf("ashby=%+v err=%v", as, err)
	}
}

func TestOneEmployerFailingKeepsTheRest(t *testing.T) {
	client, _ := onboardedUser(t)
	httpclienttest.New(client).
		Respond("api.lever.co/v0/postings/toptal*", httpclienttest.JSON([]any{map[string]any{"id": "a", "text": "Dev", "applyUrl": "https://jobs.lever.co/toptal/a/apply", "workplaceType": "remote"}})).
		Respond("api.lever.co/*", httpclienttest.Text("not json"))
	visit := &jobfeeds.Visit{}
	listings, err := jobfeeds.Lever(client.Context(), visit)
	if err == nil || len(listings) != 1 || visit.Seen() != nil {
		t.Fatalf("listings=%+v err=%v seen=%v", listings, err, visit.Seen())
	}
}

func TestTheEmployersFormComesBeforeTheAdvertAndIsAppliedToOnce(t *testing.T) {
	client, user := onboardedUser(t)
	ctx := client.Context()
	save := func(source, id string) models.JobPosting {
		t.Helper()
		saved, err := actions.SaveListings(ctx, source, []jobfeeds.Listing{{
			Source: source, ExternalID: id, Title: "Zebra Engineer", Company: "Zebra Co", Location: "Remote · Anywhere", URL: "https://" + id + ".test/x", PostedAt: time.Now(),
		}})
		if err != nil || len(saved.New) != 1 {
			t.Fatalf("%s: %+v err=%v", source, saved, err)
		}
		return saved.New[0]
	}
	advert, direct := save("Himalayas", "advert"), save("Greenhouse", "direct")
	for id, score := range map[string]int{advert.ID: 99, direct.ID: 96} {
		if _, err := model.Upsert(ctx, []models.JobMatch{{UserID: user.ID, JobPostingID: id, State: "new", Score: score}}, []string{"user_id", "job_posting_id"}, "score"); err != nil {
			t.Fatal(err)
		}
	}

	page := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()
	if got := jobID(t, page, "Zebra Engineer"); got != direct.ID {
		t.Errorf("listed %s, want the employer's own form %s", got, direct.ID)
	}

	settings := models.Settings{}
	settings.Autonomy.Level, settings.Autonomy.Channels.Forms = "autonomous", true
	count := func() (n int) {
		t.Helper()
		matches, err := actions.JobsToApplyTo(ctx, &user, settings, 200)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range matches {
			if m.JobPostingID == advert.ID || m.JobPostingID == direct.ID {
				n++
			}
		}
		return n
	}
	if n := count(); n != 1 {
		t.Fatalf("the agent would apply %d times", n)
	}
	if err := model.Create(ctx, &models.Application{UserID: user.ID, JobPostingID: &advert.ID, Company: "Zebra Co", Title: "Zebra Engineer", Stage: "applied", Channel: "ats"}); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 0 {
		t.Fatalf("it was applied to already, but would go again %d times", n)
	}
}
