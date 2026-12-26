package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/actions"
	"app/models"
	"app/services"
	"app/support/formfill"
)

func answersTo(t *testing.T, client *laraveltest.Client, url string, fields ...formfill.Field) map[string]string {
	t.Helper()
	got := client.PostJSON(url+"/form-answers", map[string]any{"url": "https://acme.example/apply", "title": "Apply", "submit": "go", "fields": fields}).AssertOK().JSON[formAnswers]()
	values := map[string]string{}
	for _, a := range got.Answers {
		values[a.ID] = a.Value
	}

	return values
}

func TestPersonalQuestionsAreAnsweredOnceForEveryForm(t *testing.T) {
	client, _ := formUser(t, "review", false, nil)
	services.From(client.Context()).Browser = nil
	services.From(client.Context()).Sites = formfill.Sites{Private: true}
	app := applyToForm(t, client)
	url := "/api/v1/applications/" + app.ID
	yesNo := []string{"Yes", "No"}
	ask := []formfill.Field{
		{ID: "uk", Kind: "choice", Label: "Are you legally authorised to work in the United Kingdom?", Required: true, Options: yesNo},
		{ID: "home", Kind: "choice", Label: "Are you legally authorized to work in the US (or country of your residence)?", Required: true, Options: yesNo},
		{ID: "visa", Kind: "choice", Label: "Will you require visa sponsorship to work in Uganda?", Required: true, Options: yesNo},
		{ID: "both", Kind: "choice", Label: "Are you authorised to work in Uganda, or do you need sponsorship?", Required: true, Options: yesNo},
		{ID: "passport", Kind: "text", Label: "Passport Country", Required: true},
		{ID: "people", Kind: "combo", Label: "Please indicate your nationality", Required: true, Options: []string{"Kenyan", "Ugandan"}},
		{ID: "gender", Kind: "choice", Label: "Please confirm your gender?", Options: []string{"Male", "Female", "Prefer not to disclose"}},
		{ID: "race", Kind: "choice", Label: "What ethnicity do you identify as?", Options: []string{"Asian", "Black", "I'd prefer not to say"}},
		{ID: "privacy", Kind: "tick", Label: "I have read the Privacy Notice", Required: true},
		{ID: "news", Kind: "tick", Label: "Use my data to send me marketing", Required: true},
		{ID: "notice", Kind: "text", Label: "What is your notice period?", Required: true},
		{ID: "pay", Kind: "text", Label: "Salary expectations", Required: true},
		{ID: "gross", Kind: "number", Label: "What are your annual salary expectations in USD?", Required: true},
		{ID: "bare", Kind: "number", Label: "Salary expectations", Required: true},
		{ID: "before", Kind: "choice", Label: "Have you previously worked for us?", Required: true, Options: yesNo},
		{ID: "called", Kind: "text", Label: "Preferred Name", Required: true},
		{ID: "lives", Kind: "combo", Label: "What is your current country of residence?", Required: true, Options: []string{"Kenya", "Uganda"}},
		{ID: "inuk", Kind: "combo", Label: "Are you located in the UK?", Required: true, Options: yesNo},
		{ID: "auto", Kind: "file", Label: "Autofill from resume"},
	}

	// Nothing personal is guessed, but the profile says where they live.
	got := answersTo(t, client, url, ask...)
	for _, id := range []string{"uk", "home", "visa", "both", "passport", "people", "gender", "race", "privacy", "news", "notice", "pay", "gross", "bare", "before", "auto"} {
		if v, ok := got[id]; ok {
			t.Errorf("%s was guessed: %q", id, v)
		}
	}
	if got["lives"] != "Uganda" || got["inuk"] != "No" || got["called"] != "Amina" {
		t.Errorf("from the profile: %v", got)
	}

	client.PutJSON("/api/v1/common-answers", map[string]any{"gender": "robot"}).AssertStatus(422)
	client.PutJSON("/api/v1/common-answers", map[string]any{
		"preferredName": "Mina", "nationality": "Uganda", "workCountries": []string{"Uganda"}, "noticePeriod": "1 month", "salaryAmount": 2000, "salaryCurrency": "usd",
		"gender": "female", "keepPrivate": true, "agreePrivacy": true, "allEmployers": true,
	}).AssertOK()
	client.GetJSON("/api/v1/common-answers").AssertOK().AssertJSONPath("salaryCurrency", "USD")
	got = answersTo(t, client, url, ask...)
	for id, want := range map[string]string{
		"uk": "No", "home": "Yes", "visa": "No", "both": "", "passport": "Uganda", "people": "Ugandan", "gender": "Female", "race": "I'd prefer not to say",
		"privacy": "yes", "news": "", "notice": "1 month", "pay": "USD 2,000 a month before tax", "gross": "24000", "bare": "", "before": "No", "called": "Mina",
	} {
		if got[id] != want {
			t.Errorf("%s = %q, want %q", id, got[id], want)
		}
	}
}

func TestAutoDraftsEveryQuestionForTheUserToCheck(t *testing.T) {
	client, _ := formUser(t, "review", false, employerForm(salary, motivation,
		formfill.Field{ID: "notice", Kind: "text", Label: "What is your notice period?", Required: true}))
	app := applyToForm(t, client)
	url := "/api/v1/applications/" + app.ID
	ids := map[string]string{}
	var all []string
	for _, q := range client.GetJSON(url + "/draft").AssertOK().JSON[models.Draft]().Questions {
		ids[q.Label] = q.ID
		all = append(all, q.ID)
	}
	ask := func() actions.Suggested {
		return client.PostJSON(url+"/auto-answers", map[string]any{"questions": all}).AssertOK().JSON[actions.Suggested]()
	}
	client.PutJSON("/api/v1/common-answers", map[string]any{"noticePeriod": "1 month"}).AssertOK()

	// Without AI it still gives what the user told it.
	if got := ask(); len(got.Answers) != 1 || got.Answers[ids["What is your notice period?"]] != "1 month" || len(got.Guesses) != 0 {
		t.Errorf("without AI: %+v", got)
	}

	linkAI(t, client, func(system, _ string) string {
		if !strings.Contains(system, "checks and corrects every one") {
			return "not a letter"
		}
		return `{"answers": {"` + ids["Expected salary"] + `": "USD 2,500 a month", "` + ids["Why do you want this job?"] + `": "I run Go services.", "pay": "3000", "born": null}}`
	})
	got := ask()
	if got.Answers[ids["Expected salary"]] != "USD 2,500 a month" || got.Answers[ids["Why do you want this job?"]] == "" || len(got.Guesses) != 2 {
		t.Errorf("drafts = %+v", got)
	}
	// They're suggestions until the user saves them.
	for _, q := range client.GetJSON(url + "/draft").AssertOK().JSON[models.Draft]().Questions {
		if q.Answer != "" {
			t.Errorf("%q was saved as %q", q.Label, q.Answer)
		}
	}
	client.PostJSON(url+"/auto-answers", map[string]any{"questions": []string{}}).AssertStatus(422)

	// The same on the employer's own page, for what was left there.
	born := formfill.Field{ID: "born", Kind: "text", Label: "National ID number", Required: true}
	left := client.PostJSON(url+"/form-answers", map[string]any{"url": "https://acme.example/apply", "auto": true, "fields": []formfill.Field{salary, born}}).AssertOK().JSON[formAnswers]()
	if len(left.Answers) != 1 || left.Answers[0].Value != "3000" || len(left.Left) != 1 || left.Left[0] != "National ID number" {
		t.Errorf("on their form: %+v", left)
	}
	client.PostJSON(url+"/form-answers", map[string]any{"url": "https://www.linkedin.com/jobs/1", "auto": true, "fields": []formfill.Field{salary}}).AssertStatus(409)
	// Without being asked to, it still never makes up a salary.
	if plain := answersTo(t, client, url, append(employerForm().form.Fields, salary)...); plain["pay"] != "" {
		t.Errorf("salary was made up: %v", plain)
	}
}

func TestAutoWritesWhatAnAdvertWantsInTheEmail(t *testing.T) {
	client, _ := formUser(t, "review", false, employerForm())
	app := applyToForm(t, client)
	url := "/api/v1/applications/" + app.ID
	questions := `[{"id":"ask-1","label":"Send your application to x@y.z?","kind":"choice","options":["Yes, send it there"],"required":true,"answer":""},{"id":"ask-2","label":"Add what they ask for to your message","hint":"a project you built","kind":"choice","options":["It's in the message"],"required":true,"answer":""}]`
	if _, err := db.Table("applications").WhereEq("id", app.ID).Update(client.Context(), db.Values{"draft": db.Raw("jsonb_set(draft::jsonb, '{questions}', '" + strings.ReplaceAll(questions, "'", "''") + "'::jsonb)")}); err != nil {
		t.Fatal(err)
	}
	linkAI(t, client, func(_, prompt string) string {
		if !strings.Contains(prompt, "a project you built") {
			return "not a letter"
		}
		return `{"answers": {"ask-2": "I built a deployment tool in Go."}}`
	})
	got := client.PostJSON(url+"/auto-answers", map[string]any{"questions": []string{"ask-1", "ask-2"}}).AssertOK().JSON[actions.Suggested]()
	if got.Message != "I built a deployment tool in Go." || got.Answers["ask-1"] != "Yes, send it there" || got.Answers["ask-2"] != "It's in the message" {
		t.Errorf("suggested = %+v", got)
	}
}

func TestAJobFromTheEmployersOwnListWasFoundOnTheirCareersPage(t *testing.T) {
	client, _ := formUser(t, "review", false, employerForm())
	app := applyToForm(t, client)
	url := "/api/v1/applications/" + app.ID
	heard := []formfill.Field{
		{ID: "text", Kind: "text", Label: "Where did you hear about this vacancy?"},
		{ID: "pick", Kind: "choice", Label: "How did you hear about us?", Options: []string{"LinkedIn", "Job board", "Company website"}},
	}
	for source, want := range map[string][2]string{"Ashby": {"Your careers page", "Company website"}, "Remotive": {"Remotive", "Job board"}} {
		if _, err := db.Table("job_postings").WhereEq("title", "DevOps Engineer").Update(client.Context(), db.Values{"source": source}); err != nil {
			t.Fatal(err)
		}
		if got := answersTo(t, client, url, append(employerForm().form.Fields, heard...)...); got["text"] != want[0] || got["pick"] != want[1] {
			t.Errorf("%s: %v", source, got)
		}
	}
}
