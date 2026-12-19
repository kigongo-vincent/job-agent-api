package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/support/jobfeeds"
	"app/tests"
)

var googleEnv = laraveltest.Env(map[string]string{"GOOGLE_CLIENT_ID": "id", "GOOGLE_CLIENT_SECRET": "secret"})

// gmailUser is an onboarded user who connected Gmail for sending and reading.
func gmailUser(t *testing.T) (*laraveltest.Client, models.User) {
	t.Helper()
	client, user := onboardedUser(t, googleEnv, laraveltest.FakeDisk("local"))
	token := crypt.NewEncrypted(social.Token{Access: "live", Refresh: "refresh", ExpiresAt: date.Now(client.Context()).Add(24 * 3600e9)})
	err := model.Update(client.Context(), &user, db.Values{"google_token": token, "google_grants": db.NewJSON(models.GoogleGrants{GmailSend: true, GmailRead: true})})
	if err != nil {
		t.Fatal(err)
	}

	return client.ActingAs(&user), user
}

func sentApplication(t *testing.T, client *laraveltest.Client) models.Application {
	t.Helper()
	page := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()
	client.PostJSON("/api/v1/jobs/"+jobID(t, page, "Full-stack Developer")+"/apply", nil).AssertOK()
	app := client.GetJSON("/api/v1/applications").AssertOK().JSON[[]models.Application]()[0]
	client.Upload("/api/v1/documents", map[string][]string{"kind": {"cv"}}, webtest.File{Field: "file", Name: "cv.pdf", Content: pdf}).AssertCreated()
	client.PostJSON("/api/v1/applications/"+app.ID+"/send", map[string]any{
		"answers": map[string]string{"why": "I build health software."}, "documents": map[string]any{}, "message": nil,
	}).AssertOK().AssertJSONPath("stage", "submitted")

	return app
}

func TestSendingAnEmailApplicationGoesOutFromGmail(t *testing.T) {
	client, _ := gmailUser(t)
	queue := queuetest.New(client)
	gmail := httpclienttest.New(client).
		Respond("gmail.googleapis.com/upload/*", httpclienttest.JSON(map[string]any{"id": "msg-1", "threadId": "thread-1"}))

	app := sentApplication(t, client)
	queue.AssertPushed(func(job queuetest.Job[jobs.SendApplication]) bool { return job.Job.ApplicationID == app.ID })
	client.GetJSON("/api/v1/applications").AssertOK().AssertJSONPathWhere("0.sendsAt", func(at string) bool { return at != "" })

	client.PostJSON("/api/v1/applications/"+app.ID+"/send-now", nil).AssertOK()
	queue.AssertPushedTimes[jobs.SendApplication](2)

	client.Attempt(jobs.SendApplication{ApplicationID: app.ID}).AssertSucceeded()
	gmail.AssertSent(func(r *httpclienttest.Request) bool {
		body := string(r.Body)
		return r.Header.Get("Content-Type") == "message/rfc822" &&
			strings.Contains(body, "To: jobs@nilehealth.example") &&
			strings.Contains(body, `filename="cv.pdf"`)
	})
	client.AssertDatabaseHas("applications", map[string]any{"id": app.ID, "stage": "submitted", "detail": "Sent from Gmail", "gmail_thread_id": "thread-1", "send_at": nil})
	client.PostJSON("/api/v1/applications/"+app.ID+"/send-now", nil).AssertConflict().AssertJSONPath("error.code", "not_queued")

	client.GetJSON("/api/v1/applications/"+app.ID).AssertOK().
		AssertJSONPath("email.sent", true).
		AssertJSONPath("email.to", "jobs@nilehealth.example").
		AssertJSONPath("email.threadUrl", "https://mail.google.com/mail/#all/thread-1").
		AssertJSONPath("documents.0.fileName", "cv.pdf").
		AssertJSONPath("questions.0.answer", "I build health software.").
		AssertJSONPath("timeline.1.label", "Applied").
		AssertJSONPathWhere("job.location", func(l string) bool { return l != "" })
	client.GetJSON("/api/v1/applications/nope").AssertNotFound()
}

func TestAnApplicationMovedBackToDraftsIsNotSent(t *testing.T) {
	client, _ := gmailUser(t)
	queuetest.New(client)
	gmail := httpclienttest.New(client)

	app := sentApplication(t, client)
	client.PatchJSON("/api/v1/applications/"+app.ID, map[string]any{"stage": "draft"}).AssertOK().AssertJSONPath("sendsAt", nil)

	client.Attempt(jobs.SendApplication{ApplicationID: app.ID}).AssertSucceeded()
	gmail.AssertNothingSent()
}

func TestEmailApplicationsNeedGmail(t *testing.T) {
	client, _ := onboardedUser(t, laraveltest.FakeDisk("local"))
	page := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()
	client.PostJSON("/api/v1/jobs/"+jobID(t, page, "Full-stack Developer")+"/apply", nil).AssertOK()
	app := client.GetJSON("/api/v1/applications").AssertOK().JSON[[]models.Application]()[0]
	client.Upload("/api/v1/documents", map[string][]string{"kind": {"cv"}}, webtest.File{Field: "file", Name: "cv.pdf", Content: pdf}).AssertCreated()

	client.PostJSON("/api/v1/applications/"+app.ID+"/send", map[string]any{
		"answers": map[string]string{"why": "I build health software."}, "documents": map[string]any{}, "message": nil,
	}).AssertConflict().AssertJSONPath("error.code", "grant_missing")
}

func TestEmployerRepliesMoveApplicationsAlong(t *testing.T) {
	client, user := gmailUser(t)
	queuetest.New(client)
	reply := func(id, from, subject, snippet string) map[string]any {
		return map[string]any{
			"id": id, "threadId": "thread-1", "snippet": snippet, "internalDate": "4102444800000",
			"payload": map[string]any{"headers": []map[string]string{{"name": "From", "value": from}, {"name": "Subject", "value": subject}}},
		}
	}
	httpclienttest.New(client).
		Respond("gmail.googleapis.com/upload/*", httpclienttest.JSON(map[string]any{"id": "msg-1", "threadId": "thread-1"})).
		Respond("gmail.googleapis.com/gmail/v1/users/me/threads/*", httpclienttest.JSON(map[string]any{"messages": []any{
			reply("msg-1", user.Name+" <"+user.Email+">", "Application", "Hello team"),
			reply("msg-2", "Nile HR <jobs@nilehealth.example>", "Re: Application", "Thanks! We'd like to schedule an interview next week."),
		}})).
		Respond("gmail.googleapis.com/gmail/v1/users/me/messages*", httpclienttest.JSON(map[string]any{"messages": []any{}}))

	app := sentApplication(t, client)
	client.Attempt(jobs.SendApplication{ApplicationID: app.ID}).AssertSucceeded()

	changed, err := actions.SyncInbox(client.Context())
	if err != nil || changed != 1 {
		t.Fatalf("changed=%d err=%v", changed, err)
	}
	client.AssertDatabaseHas("applications", map[string]any{"id": app.ID, "stage": "interview", "updated_by": "inbox_ai"})
}

func TestTheJobFinderImportsMatchingRemoteJobsOnce(t *testing.T) {
	client, user := onboardedUser(t)
	httpclienttest.New(client).
		Respond("remotive.com/*", httpclienttest.JSON(map[string]any{"jobs": []any{
			map[string]any{"id": 101, "url": "https://remotive.com/remote-jobs/101", "title": "Senior Backend Engineer", "company_name": "Acme", "tags": []string{"go"}, "publication_date": "2026-12-14T20:34:41", "candidate_required_location": "Worldwide", "description": "<p>Build &amp; ship APIs.</p>"},
			map[string]any{"id": 102, "url": "https://remotive.com/remote-jobs/102", "title": "Account Executive", "company_name": "Acme", "publication_date": "2026-12-14T20:34:41"},
		}})).
		Respond("remoteok.com/*", httpclienttest.JSON([]any{map[string]any{"legal": "notice"}})).
		Respond("www.arbeitnow.com/*", httpclienttest.JSON(map[string]any{"data": []any{
			map[string]any{"slug": "go-dev", "company_name": "Berlin Co", "title": "Software Engineer (Go)", "remote": true, "url": "https://arbeitnow.com/go-dev", "created_at": 1797566142},
			map[string]any{"slug": "office-dev", "company_name": "Berlin Co", "title": "Software Engineer", "remote": false, "url": "https://arbeitnow.com/office-dev", "created_at": 1797566142},
		}}))

	ctx := client.Context()
	crawl := func() models.CrawlerRun {
		t.Helper()
		run, err := actions.StartCrawl(ctx, "Remotive", "admin")
		if err != nil {
			t.Fatal(err)
		}
		client.Attempt(jobs.CrawlJobs{RunID: run.ID}).AssertSucceeded()
		run, err = model.Find[models.CrawlerRun](ctx, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		return run
	}
	if run := crawl(); run.Status != models.CrawlSucceeded || run.Found != 1 || run.Imported != 1 {
		t.Fatalf("first run = %s found=%d imported=%d", run.Status, run.Found, run.Imported)
	}
	client.AssertDatabaseHas("job_postings", map[string]any{"source": "Remotive", "external_id": "101", "summary": "Build & ship APIs.", "work_mode": "remote"})
	client.AssertDatabaseMissing("job_postings", map[string]any{"title": "Account Executive"})

	posting, err := model.Query[models.JobPosting]().WhereEq("external_id", "101").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("job_matches", map[string]any{"user_id": user.ID, "job_posting_id": posting.ID})

	if run := crawl(); run.Imported != 0 {
		t.Fatalf("second run imported %d, want 0", run.Imported)
	}
}

func TestArbeitnowKeepsRemoteRolesOnly(t *testing.T) {
	client, _ := onboardedUser(t)
	httpclienttest.New(client).Respond("www.arbeitnow.com/*", httpclienttest.JSON(map[string]any{"data": []any{
		map[string]any{"slug": "go-dev", "company_name": "Berlin Co", "title": "Software Engineer (Go)", "remote": true, "url": "https://arbeitnow.com/go-dev", "created_at": 1797566142},
		map[string]any{"slug": "office-dev", "company_name": "Berlin Co", "title": "Software Engineer", "remote": false, "url": "https://arbeitnow.com/office-dev", "created_at": 1797566142},
	}}))
	listings, err := jobfeeds.Arbeitnow(client.Context(), &jobfeeds.Visit{})
	if err != nil || len(listings) != 1 || listings[0].ExternalID != "go-dev" {
		t.Fatalf("listings=%+v err=%v", listings, err)
	}
}

func TestAdminsControlTheCrawler(t *testing.T) {
	client, _ := adminClient(t)
	queue := queuetest.New(client)

	client.GetJSON("/api/v1/admin/crawler").AssertOK().AssertJSONCount("sources", len(jobfeeds.All)).AssertJSONPath("paused", false)
	client.PatchJSON("/api/v1/admin/crawler", map[string]any{
		"paused": true, "extraTitles": []string{"Data Analyst"}, "sources": map[string]any{"RemoteOK": map[string]any{"enabled": false, "everyHours": 12}},
	}).AssertOK().AssertJSONPath("paused", true).AssertJSONPath("extraTitles", []any{"Data Analyst"})
	client.PatchJSON("/api/v1/admin/crawler", map[string]any{"sources": map[string]any{"Nope": map[string]any{"enabled": true}}}).AssertStatus(422)

	runs := client.PostJSON("/api/v1/admin/crawler/runs", map[string]string{"source": "all"}).AssertCreated().JSON[[]map[string]any]()
	if len(runs) != len(jobfeeds.All)-1 {
		t.Fatalf("started %d runs, want every board but RemoteOK", len(runs))
	}
	queue.AssertPushedTimes[jobs.CrawlJobs](len(jobfeeds.All) - 1)
	client.PostJSON("/api/v1/admin/crawler/runs", map[string]string{"source": "Remotive"}).AssertConflict().AssertJSONPath("error.code", "crawl_running")

	id := runs[0]["id"].(string)
	client.DeleteJSON("/api/v1/admin/crawler/runs/"+id).AssertOK().AssertJSONPath("status", "cancelled")
	client.GetJSON("/api/v1/admin/crawler/runs/"+id).AssertOK().AssertJSONPath("log.1.text", "Cancelled before it started")
}

func TestTheScheduleQueuesDueBoardsUnlessPaused(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	runs, err := actions.DueCrawls(ctx)
	if err != nil || len(runs) != len(jobfeeds.All) {
		t.Fatalf("due=%d err=%v, want every board", len(runs), err)
	}
	if runs, _ := actions.DueCrawls(ctx); len(runs) != 0 {
		t.Fatalf("queued %d again while the first runs are active", len(runs))
	}

	if _, err := db.Table("crawler_settings").WhereEq("id", 1).Update(ctx, db.Values{"paused": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("crawler_runs").Update(ctx, db.Values{"status": models.CrawlSucceeded, "created_at": date.Now(ctx).Add(-24 * 3600e9)}); err != nil {
		t.Fatal(err)
	}
	if runs, _ := actions.DueCrawls(ctx); len(runs) != 0 {
		t.Fatalf("queued %d while paused", len(runs))
	}
}
