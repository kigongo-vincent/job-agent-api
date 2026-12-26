package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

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

func TestAutoAnswersAQuestionThatWaitsForTheUser(t *testing.T) {
	browser := employerForm(salary, motivation,
		formfill.Field{ID: "stack", Kind: "text", Label: "What is your main programming language?", Required: true},
		formfill.Field{ID: "notice", Kind: "text", Label: "What is your notice period?", Required: true})
	client, _ := formUser(t, "review", false, browser)
	app := applyToForm(t, client)
	url := "/api/v1/applications/" + app.ID

	ids := map[string]string{}
	var all []string
	for _, q := range client.GetJSON(url + "/draft").AssertOK().JSON[models.Draft]().Questions {
		ids[q.Label] = q.ID
		all = append(all, q.ID)
	}
	client.PutJSON("/api/v1/common-answers", map[string]any{"noticePeriod": "1 month"}).AssertOK()
	linkAI(t, client, func(system, prompt string) string {
		if strings.Contains(prompt, "salary") {
			t.Error("a personal question went to the AI")
		}
		return `{"answers": {"` + ids["What is your main programming language?"] + `": "Go", "` + ids["Expected salary"] + `": "5"}}`
	})

	got := client.PostJSON(url+"/auto-answers", map[string]any{"questions": all}).AssertOK().JSON[struct {
		Answers map[string]string `json:"answers"`
	}]().Answers
	if got[ids["What is your notice period?"]] != "1 month" || got[ids["What is your main programming language?"]] != "Go" {
		t.Errorf("answers = %v", got)
	}
	if answer, ok := got[ids["Expected salary"]]; ok {
		t.Errorf("it made up a salary: %q", answer)
	}
	// They're suggestions until the user saves them.
	for _, q := range client.GetJSON(url + "/draft").AssertOK().JSON[models.Draft]().Questions {
		if q.Answer != "" {
			t.Errorf("%q was saved as %q", q.Label, q.Answer)
		}
	}
	client.PostJSON(url+"/auto-answers", map[string]any{"questions": []string{}}).AssertStatus(422)
}
