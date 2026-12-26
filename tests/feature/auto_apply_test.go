package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/jobs"
	"app/models"
)

// autonomousUser has Gmail connected, a CV uploaded and the agent set to level.
func autonomousUser(t *testing.T, level string) (*laraveltest.Client, models.User) {
	t.Helper()
	client, user := gmailUser(t)
	client.Upload("/api/v1/documents", map[string][]string{"kind": {"cv"}}, webtest.File{Field: "file", Name: "cv.pdf", Content: pdf}).AssertCreated()
	saveAgent(t, client, level, false)
	// The demo job that takes email and asks no questions...
	if _, err := db.Table("job_matches").WhereRaw("job_posting_id in (select id from job_postings where title = 'Frontend Developer')").Update(client.Context(), db.Values{"score": 90}); err != nil {
		t.Fatal(err)
	}

	return client, user
}

func saveAgent(t *testing.T, client *laraveltest.Client, level string, paused bool) {
	t.Helper()
	client.PutJSON("/api/v1/settings", map[string]any{
		"autonomy": map[string]any{"level": level, "threshold": 85, "channels": map[string]bool{"email": true, "forms": false}, "dailyCap": 10},
		"paused":   paused, "weeklyCap": 40, "undoMinutes": 10, "blocklist": []string{}, "notifications": map[string]bool{},
	}).AssertOK()
}

func applicationTo(t *testing.T, client *laraveltest.Client, title string) (models.Application, bool) {
	t.Helper()
	app, err := model.Query[models.Application]().WhereEq("title", title).First(client.Context())
	if err != nil && !db.IsNotFound(err) {
		t.Fatal(err)
	}

	return app, err == nil
}

func TestTheAgentAppliesOnItsOwnWhenAllowed(t *testing.T) {
	client, user := autonomousUser(t, "autonomous")
	queue := queuetest.New(client)
	gmail := httpclienttest.New(client).Respond("gmail.googleapis.com/upload/*", httpclienttest.JSON(map[string]any{"id": "m", "threadId": "t"}))

	client.Attempt(jobs.AutoApply{UserID: user.ID}).AssertSucceeded()

	app, ok := applicationTo(t, client, "Frontend Developer")
	if !ok || app.Stage != "submitted" || app.UpdatedBy != "system" || app.SendAt == nil {
		t.Fatalf("the agent didn't send it: %+v", app)
	}
	if letter := app.Draft.V.CoverLetter; letter == nil || letter.Tone != "formal" || letter.Source != "template" {
		t.Fatalf("it went without the formal letter: %+v", letter)
	}
	queue.AssertPushed(func(job queuetest.Job[jobs.SendApplication]) bool { return job.Job.ApplicationID == app.ID })

	// The scam posting is never applied to, and a second run repeats nothing...
	client.AssertDatabaseMissing("applications", map[string]any{"company": "QuickHire Overseas"})
	client.Attempt(jobs.AutoApply{UserID: user.ID}).AssertSucceeded()
	client.AssertDatabaseHas("applications", map[string]any{"id": app.ID, "stage": "submitted"})
	if n, err := model.Query[models.Application]().WhereEq("title", app.Title).Count(client.Context()); err != nil || n != 1 {
		t.Fatalf("applied %d times (%v)", n, err)
	}

	client.Attempt(jobs.SendApplication{ApplicationID: app.ID}).AssertSucceeded()
	gmail.AssertSent(func(r *httpclienttest.Request) bool {
		return strings.Contains(string(r.Body), "To: hr@matooke.example") && strings.Contains(string(r.Body), "cv.pdf")
	})
}

func TestTheAgentWaitsForApprovalInReview(t *testing.T) {
	client, user := autonomousUser(t, "review")
	queuetest.New(client)
	client.Attempt(jobs.AutoApply{UserID: user.ID}).AssertSucceeded()
	client.AssertDatabaseCount("applications", 0)

	page := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()
	client.PostJSON("/api/v1/jobs/"+jobID(t, page, "Frontend Developer")+"/apply", nil).AssertOK()
	if app, _ := applicationTo(t, client, "Frontend Developer"); app.Stage != "draft" || app.Missing != 0 {
		t.Fatalf("want a finished draft, got %+v", app)
	}
}

func TestApplyingInAutonomousSendsWithoutAnotherStep(t *testing.T) {
	client, user := autonomousUser(t, "autonomous")
	queuetest.New(client)
	page := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()
	client.PostJSON("/api/v1/jobs/"+jobID(t, page, "Frontend Developer")+"/apply", nil).AssertOK()
	app, _ := applicationTo(t, client, "Frontend Developer")
	if app.Stage != "submitted" {
		t.Fatalf("still waiting for the user: %+v", app)
	}

	// Pulled back by the user, it stays theirs...
	client.PatchJSON("/api/v1/applications/"+app.ID, map[string]any{"stage": "draft"}).AssertOK()
	client.Attempt(jobs.AutoApply{UserID: user.ID}).AssertSucceeded()
	client.AssertDatabaseHas("applications", map[string]any{"id": app.ID, "stage": "draft"})

	// A job that takes applications on its own site can't be sent...
	client.PostJSON("/api/v1/jobs/"+jobID(t, page, "DevOps Engineer")+"/apply", nil).AssertOK()
	client.AssertDatabaseHas("applications", map[string]any{"title": "DevOps Engineer", "stage": "draft", "missing": 0, "needs": "Finish on their site"})
}

func TestPausingHoldsWhatTheAgentQueued(t *testing.T) {
	client, user := autonomousUser(t, "autonomous")
	queuetest.New(client)
	gmail := httpclienttest.New(client)
	client.Attempt(jobs.AutoApply{UserID: user.ID}).AssertSucceeded()
	app, _ := applicationTo(t, client, "Frontend Developer")

	saveAgent(t, client, "autonomous", true)
	client.Attempt(jobs.SendApplication{ApplicationID: app.ID}).AssertSucceeded()
	gmail.AssertNothingSent()
	client.AssertDatabaseHas("applications", map[string]any{"id": app.ID, "stage": "draft", "submitted_at": nil})
	client.Attempt(jobs.AutoApply{UserID: user.ID}).AssertSucceeded()
	client.AssertDatabaseHas("applications", map[string]any{"id": app.ID, "stage": "draft"})

	saveAgent(t, client, "autonomous", false)
	client.Attempt(jobs.AutoApply{UserID: user.ID}).AssertSucceeded()
	client.AssertDatabaseHas("applications", map[string]any{"id": app.ID, "stage": "submitted"})
}

func TestTheAgentIsAsPickyAsAsked(t *testing.T) {
	for pick, applies := range map[string]bool{"broad": true, "": true, "close": true, "exact": false} {
		t.Run("pick "+pick, func(t *testing.T) {
			client, user := autonomousUser(t, "autonomous")
			queuetest.New(client)
			client.PutJSON("/api/v1/settings", map[string]any{
				"autonomy": map[string]any{"level": "autonomous", "threshold": 85, "pick": pick, "channels": map[string]bool{"email": true, "forms": false}, "dailyCap": 10},
				"paused":   false, "weeklyCap": 40, "undoMinutes": 10, "blocklist": []string{}, "notifications": map[string]bool{},
			}).AssertOK()
			// The right role, but not every skill...
			if _, err := db.Table("job_matches").WhereRaw("job_posting_id in (select id from job_postings where title = 'Frontend Developer')").Update(client.Context(), db.Values{
				"checks": `[{"name":"Role","answer":"yes","text":""},{"name":"Skills","answer":"partly","text":""}]`,
			}); err != nil {
				t.Fatal(err)
			}

			client.Attempt(jobs.AutoApply{UserID: user.ID}).AssertSucceeded()
			if _, ok := applicationTo(t, client, "Frontend Developer"); ok != applies {
				t.Fatalf("applied: %v, want %v", ok, applies)
			}
		})
	}
}
