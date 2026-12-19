package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/services"
	"app/support/formfill"
)

// fakeBrowser is an employer's site: its form, and what it says once sent.
type fakeBrowser struct {
	form, after formfill.Page
	opened      int
	filled      map[string]string
	sent        int
	onSend      func()
}

func (b *fakeBrowser) Open(context.Context, string) (formfill.Session, error) {
	b.opened++
	b.filled = map[string]string{}

	return &fakeSession{b: b}, nil
}

func (b *fakeBrowser) Allowed(context.Context, string) bool { return true }

type fakeSession struct {
	b    *fakeBrowser
	sent bool
}

func (s *fakeSession) Go(context.Context, string) error { return nil }

func (s *fakeSession) Read(context.Context) (formfill.Page, error) {
	if s.sent {
		return s.b.after, nil
	}
	return s.b.form, nil
}

func (s *fakeSession) Fill(_ context.Context, answers []formfill.Answer) ([]string, error) {
	for _, a := range answers {
		s.b.filled[a.ID] = a.Value
		if a.File != nil {
			s.b.filled[a.ID] = a.File.Name
		}
	}
	return nil, nil
}

func (s *fakeSession) Press(context.Context, string) error {
	if s.b.onSend != nil {
		s.b.onSend()
	}
	s.sent = true
	s.b.sent++
	return nil
}

func (s *fakeSession) Picture(context.Context) ([]byte, error) { return []byte("jpeg"), nil }
func (s *fakeSession) Close()                                  {}

func employerForm(extra ...formfill.Field) *fakeBrowser {
	return &fakeBrowser{
		form: formfill.Page{URL: "https://acme.example/apply", Title: "Apply", Submit: "go", Fields: append([]formfill.Field{
			{ID: "first", Kind: "text", Label: "First name", Required: true},
			{ID: "last", Kind: "text", Label: "Last name", Required: true},
			{ID: "mail", Kind: "email", Label: "Email", Required: true},
			{ID: "cv", Kind: "file", Label: "CV", Required: true},
			{ID: "country", Kind: "choice", Label: "Country", Required: true, Options: []string{"Kenya", "Uganda"}},
			{ID: "ref", Kind: "text", Label: "Referee name"},
		}, extra...)},
		after: formfill.Page{URL: "https://acme.example/done", Text: "Thank you for applying"},
	}
}

var salary = formfill.Field{ID: "pay", Kind: "text", Label: "Expected salary", Required: true}
var motivation = formfill.Field{ID: "why", Kind: "long", Label: "Why do you want this job?", Required: true}

// formUser is a user whose DevOps job takes applications on a web form.
func formUser(t *testing.T, level string, submit bool, browser *fakeBrowser) (*laraveltest.Client, models.User) {
	t.Helper()
	client, user := autonomousUser(t, level)
	saveForms(t, client, level, submit, 10)
	if _, err := db.Table("job_postings").WhereEq("title", "DevOps Engineer").Update(client.Context(), db.Values{"apply_url": "https://acme.example/jobs/1"}); err != nil {
		t.Fatal(err)
	}
	services.From(client.Context()).Browser = browser

	return client, user
}

func saveForms(t *testing.T, client *laraveltest.Client, level string, submit bool, cap int) {
	t.Helper()
	client.PutJSON("/api/v1/settings", map[string]any{
		"autonomy": map[string]any{"level": level, "threshold": 85, "channels": map[string]bool{"email": true, "forms": true, "submitForms": submit}, "dailyCap": cap},
		"paused":   false, "weeklyCap": 40, "undoMinutes": 10, "blocklist": []string{}, "notifications": map[string]bool{},
	}).AssertOK()
}

func applyToForm(t *testing.T, client *laraveltest.Client) models.Application {
	t.Helper()
	page := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()
	client.PostJSON("/api/v1/jobs/"+jobID(t, page, "DevOps Engineer")+"/apply", nil).AssertOK()
	app, ok := applicationTo(t, client, "DevOps Engineer")
	if !ok {
		t.Fatal("no application was started")
	}

	return app
}

// linkAI points the app at a pretend Groq that answers with reply's result.
func linkAI(t *testing.T, client *laraveltest.Client, reply func(system, prompt string) string) *httpclienttest.Fake {
	t.Helper()
	ctx := client.Context()
	link, name := "https://api.groq.test/openai/v1", "openai/gpt-oss-120b"
	settings, err := actions.AISettingsOf(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("ai_settings").WhereEq("id", settings.ID).Update(ctx, db.Values{"provider": "openai", "base_url": link, "model": name, "enabled": true}); err != nil {
		t.Fatal(err)
	}
	return httpclienttest.New(client).Respond("api.groq.test/*", httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
		var body struct {
			Messages []struct{ Content string }
		}
		if err := json.Unmarshal(r.Body, &body); err != nil {
			t.Error(err)
		}
		return httpclienttest.JSON(chatAnswer(reply(body.Messages[0].Content, body.Messages[1].Content)))
	}))
}

func TestAWebFormIsFilledInAndSentWhenAllowed(t *testing.T) {
	browser := employerForm()
	client, _ := formUser(t, "autonomous", true, browser)
	app := applyToForm(t, client)

	if app.Stage != "submitted" || *app.Detail != "Sent through their form" || app.UpdatedBy != "system" || app.SubmittedAt == nil || browser.sent != 1 {
		t.Fatalf("it wasn't sent (%d): %+v %+v", browser.sent, app, app.Draft.V.Form)
	}
	for field, want := range map[string]string{"first": "Amina", "last": "Nakato", "cv": "cv.pdf", "country": "Uganda", "ref": ""} {
		if browser.filled[field] != want {
			t.Errorf("%s = %q, want %q", field, browser.filled[field], want)
		}
	}
	detail := client.GetJSON("/api/v1/applications/"+app.ID).AssertOK().AssertJSONPath("form.status", "sent").AssertJSONPath("canFill", false)
	if !strings.Contains(detail.Body, "Thank") && app.Draft.V.Form.PictureID == nil {
		t.Error("no picture was kept")
	}
	if got := client.Get("/api/v1/applications/" + app.ID + "/form/picture").AssertOK().Body; got != "jpeg" {
		t.Errorf("picture = %q", got)
	}
	client.PostJSON("/api/v1/applications/"+app.ID+"/form", nil).AssertStatus(409)
}

func TestAFormWaitsForAnswersOnlyTheUserHas(t *testing.T) {
	browser := employerForm(salary)
	client, _ := formUser(t, "autonomous", true, browser)
	app := applyToForm(t, client)
	if app.Stage != "draft" || app.Missing != 1 || app.Draft.V.Form.Status != models.FormNeedsYou || browser.sent != 0 || len(browser.filled) != 0 {
		t.Fatalf("want one question and nothing filled in: %+v %+v", app, app.Draft.V.Form)
	}
	url := "/api/v1/applications/" + app.ID + "/form"
	client.PostJSON(url, nil).AssertStatus(422)

	question := app.Draft.V.Questions[len(app.Draft.V.Questions)-1]
	client.PostJSON(url, map[string]any{"answers": map[string]string{question.ID: "UGX 5,000,000"}}).AssertOK()
	app, _ = applicationTo(t, client, "DevOps Engineer")
	if app.Stage != "submitted" || app.UpdatedBy != "user" || browser.filled["pay"] != "UGX 5,000,000" {
		t.Fatalf("it wasn't sent: %+v filled %v", app, browser.filled)
	}
}

func TestFormsAreOnlyReadUntilTheUserApproves(t *testing.T) {
	for _, c := range []struct {
		level  string
		submit bool
	}{{"review", true}, {"autonomous", false}} {
		t.Run(c.level, func(t *testing.T) {
			browser := employerForm()
			client, _ := formUser(t, c.level, c.submit, browser)
			app := applyToForm(t, client)
			if app.Stage != "draft" || browser.opened != 1 || browser.sent != 0 || len(browser.filled) != 0 || *app.Needs != "Ready to fill in and send" {
				t.Fatalf("%+v: %+v, opened %d, sent %d", c, app, browser.opened, browser.sent)
			}
			client.GetJSON("/api/v1/applications/"+app.ID+"/draft").AssertOK().AssertJSONPath("canFill", true).AssertJSONPath("form.status", "ready")
			client.PostJSON("/api/v1/applications/"+app.ID+"/form", nil).AssertOK()
			client.AssertDatabaseHas("applications", map[string]any{"id": app.ID, "stage": "submitted", "updated_by": "user"})
		})
	}
}

func TestAnUnconfirmedFormIsNeverSentTwice(t *testing.T) {
	browser := employerForm()
	client, user := formUser(t, "autonomous", true, browser)
	// The worker dies right after the click...
	browser.onSend = func() { panic("the server went away") }
	page := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()
	client.PostJSON("/api/v1/jobs/"+jobID(t, page, "DevOps Engineer")+"/apply", nil)
	app, _ := applicationTo(t, client, "DevOps Engineer")
	if err := (jobs.FillForm{ApplicationID: app.ID, Send: true}).Failed(client.Context(), errors.New("gone")); err != nil {
		t.Fatal(err)
	}
	app, _ = applicationTo(t, client, "DevOps Engineer")
	if app.Stage != "draft" || app.Draft.V.Form.Status != models.FormUnsure || app.SubmittedAt != nil {
		t.Fatalf("want it marked unsure: %+v %+v", app, app.Draft.V.Form)
	}
	opened := browser.opened
	client.PostJSON("/api/v1/applications/"+app.ID+"/form", nil).AssertStatus(409)
	client.Attempt(jobs.FillForm{ApplicationID: app.ID, Send: true}).AssertSucceeded()
	client.Attempt(jobs.AutoApply{UserID: user.ID}).AssertSucceeded()
	if browser.opened != opened {
		t.Fatal("the form was opened again")
	}
	// The user says it arrived...
	client.PostJSON("/api/v1/applications/"+app.ID+"/send", nil).AssertOK().AssertJSONPath("stage", "submitted")
}

func TestPullingAnApplicationBackStopsTheForm(t *testing.T) {
	browser := employerForm()
	client, user := formUser(t, "review", true, browser)
	app := applyToForm(t, client)
	saveForms(t, client, "autonomous", true, 0)
	client.Attempt(jobs.FillForm{ApplicationID: app.ID, Send: true, Alone: true}).AssertSucceeded()
	app, _ = applicationTo(t, client, "DevOps Engineer")
	if browser.sent != 0 || app.Stage != "draft" || app.Draft.V.Form.Status != models.FormReady {
		t.Fatalf("it went past the daily limit: %+v %+v", app, app.Draft.V.Form)
	}

	// With room again tomorrow, the agent picks it up...
	saveForms(t, client, "autonomous", true, 10)
	if _, err := db.Table("job_matches").WhereRaw("job_posting_id in (select id from job_postings where title = 'DevOps Engineer')").Update(client.Context(), db.Values{"score": 95, "blocker": nil}); err != nil {
		t.Fatal(err)
	}
	client.Attempt(jobs.AutoApply{UserID: user.ID}).AssertSucceeded()
	client.AssertDatabaseHas("applications", map[string]any{"id": app.ID, "stage": "submitted"})
}

func TestACaptchaIsLeftToTheUser(t *testing.T) {
	browser := employerForm()
	browser.form.Captcha = true
	client, _ := formUser(t, "autonomous", true, browser)
	app := applyToForm(t, client)
	if app.Stage != "draft" || app.Draft.V.Form.Status != models.FormBlocked || *app.Needs != "Finish on their site" || !strings.Contains(app.Draft.V.Reason, "person") {
		t.Fatalf("%+v %+v", app, app.Draft.V)
	}
}

func TestTheLinkedAIAnswersAFormFromTheProfile(t *testing.T) {
	browser := employerForm(salary, motivation, formfill.Field{ID: "docker", Kind: "choice", Label: "Have you used Docker at work?", Required: true, Options: []string{"Yes", "No"}})
	client, _ := formUser(t, "review", true, browser)
	fake := linkAI(t, client, func(system, prompt string) string {
		if strings.Contains(system, "job application form") {
			if strings.Contains(prompt, "salary") || strings.Contains(prompt, "@") || strings.Contains(prompt, "700 000000") {
				t.Errorf("a personal question or contact detail went to the AI:\n%s", prompt)
			}
			return "```json\n{\"answers\": {\"why\": \"I have run Go services for three years.\", \"docker\": \"yes\", \"pay\": \"lots\"}}\n```"
		}
		return "not a letter"
	})
	app := applyToForm(t, client)
	answers := map[string]models.DraftQuestion{}
	for _, q := range app.Draft.V.Questions {
		answers[q.Label] = q
	}
	if q := answers["Why do you want this job?"]; q.By != "ai" || q.Answer == "" {
		t.Errorf("motivation = %+v", q)
	}
	if q := answers["Have you used Docker at work?"]; q.By != "ai" || q.Answer != "Yes" {
		t.Errorf("docker = %+v", q)
	}
	if q := answers["Expected salary"]; q.Answer != "" || app.Missing != 1 {
		t.Errorf("salary = %+v, missing %d", q, app.Missing)
	}
	if len(fake.Sent()) != 2 {
		t.Errorf("asked the AI %d times, want the letter and the form", len(fake.Sent()))
	}
	client.AssertDatabaseHas("ai_usage", map[string]any{"feature": "form_filling"})
}

func TestTheAgentWritesForTheJobWithAI(t *testing.T) {
	client, user := autonomousUser(t, "autonomous")
	queue := queuetest.New(client)
	letter := "Dear Hiring Manager,\n\n" + strings.Repeat("I have built Go services on PostgreSQL that match what you need. ", 6) + "\n\nYours faithfully,\nAmina Nakato"
	email := "I'm applying for the Frontend Developer role. I have three years of Go and PostgreSQL. My CV and cover letter are attached."
	linkAI(t, client, func(string, string) string { return letter + "\n\n=====\n" + email })

	client.Attempt(jobs.AutoApply{UserID: user.ID}).AssertSucceeded()
	app, _ := applicationTo(t, client, "Frontend Developer")
	if app.Stage != "draft" || app.Detail == nil || *app.Detail != actions.Polishing {
		t.Fatalf("it should wait for the writing: %+v", app)
	}
	queue.AssertPushed(func(job queuetest.Job[jobs.PolishApplication]) bool { return job.Job.ApplicationID == app.ID })
	client.Attempt(jobs.PolishApplication{ApplicationID: app.ID, Score: 90}).AssertSucceeded()

	app, _ = applicationTo(t, client, "Frontend Developer")
	draft := app.Draft.V
	if app.Stage != "submitted" || draft.CoverLetter.Source != "ai" || draft.CoverLetter.Text != letter {
		t.Fatalf("stage %s, letter %+v", app.Stage, draft.CoverLetter)
	}
	if !strings.Contains(*draft.Message, email) || !strings.HasPrefix(*draft.Message, "Hello ") || !strings.HasSuffix(*draft.Message, "Amina Nakato") {
		t.Errorf("message = %q", *draft.Message)
	}
}

func TestAnUnusableLetterKeepsTheTemplate(t *testing.T) {
	client, user := autonomousUser(t, "autonomous")
	queuetest.New(client)
	linkAI(t, client, func(string, string) string { return "Dear [Company]," })
	client.Attempt(jobs.AutoApply{UserID: user.ID}).AssertSucceeded()
	app, _ := applicationTo(t, client, "Frontend Developer")
	client.Attempt(jobs.PolishApplication{ApplicationID: app.ID, Score: 90}).AssertSucceeded()
	app, _ = applicationTo(t, client, "Frontend Developer")
	if app.Stage != "submitted" || app.Draft.V.CoverLetter.Source != "template" {
		t.Fatalf("%+v %+v", app, app.Draft.V.CoverLetter)
	}
}

func TestAIImprovesTheProfileOnRequest(t *testing.T) {
	client, _ := onboardedUser(t)
	body := map[string]any{"part": "highlights", "experience": []map[string]any{{"title": "Site QS", "company": "Roko", "highlights": []string{"did boqs"}}}}
	client.PostJSON("/api/v1/writing-improvements", body).AssertStatus(503).AssertJSONPath("error.code", "ai_not_configured")
	linkAI(t, client, func(system, _ string) string {
		if strings.Contains(system, "bullet points") {
			return "- Prepared bills of quantities\n- Measured works on site"
		}
		return "Quantity surveyor in Kampala."
	})
	client.PostJSON("/api/v1/writing-improvements", body).AssertOK().AssertJSONPath("highlights.1", "Measured works on site")
	client.PostJSON("/api/v1/writing-improvements", map[string]any{"part": "summary", "headline": "QS", "summary": "qs"}).AssertOK().AssertJSONPath("summary", "Quantity surveyor in Kampala.")
	client.PostJSON("/api/v1/writing-improvements", map[string]any{"part": "highlights"}).AssertStatus(422)
}
