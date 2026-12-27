package feature_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
	"app/services"
	"app/support/formfill"
)

func saveAnswerAll(t *testing.T, client *laraveltest.Client, on bool) {
	t.Helper()
	client.PutJSON("/api/v1/settings", map[string]any{
		"autonomy": map[string]any{"level": "autonomous", "threshold": 85, "channels": map[string]bool{"email": true, "forms": true, "submitForms": true, "answerAll": on}, "dailyCap": 10},
		"paused":   false, "weeklyCap": 40, "undoMinutes": 10, "blocklist": []string{}, "notifications": map[string]bool{},
	}).AssertOK()
}

func TestAnsweringEverythingSendsAFormWithoutTheUser(t *testing.T) {
	for on, stage := range map[bool]string{true: "submitted", false: "draft"} {
		t.Run(stage, func(t *testing.T) {
			browser := employerForm(salary, motivation)
			client, _ := formUser(t, "autonomous", true, browser)
			saveAnswerAll(t, client, on)
			linkAI(t, client, func(system, _ string) string {
				if answersForms(system) {
					return `{"answers": {"why": "I run Go services.", "pay": "USD 2,500 a month"}}`
				}
				return "not a letter"
			})
			if app := applyToForm(t, client); app.Stage != stage || on && browser.filled["pay"] != "USD 2,500 a month" {
				t.Errorf("stage %s, filled %v", app.Stage, browser.filled)
			}
		})
	}
}

// answersForms tells the instructions for a form from those for a letter.
func answersForms(system string) bool { return strings.Contains(system, `{"answers"`) }

func TestAnsweringEverythingStillNeverPromisesOwnWords(t *testing.T) {
	browser := employerForm(motivation, formfill.Field{ID: "promise", Kind: "combo", Label: "I agree to use only my own words. The use of AI will disqualify my application.", Required: true, Options: []string{"Yes", "No"}})
	client, _ := formUser(t, "autonomous", true, browser)
	saveAnswerAll(t, client, true)
	linkAI(t, client, func(system, _ string) string {
		if answersForms(system) {
			t.Error("it asked the AI")
		}
		return "not a letter"
	})
	if app := applyToForm(t, client); app.Stage != "draft" || browser.sent != 0 {
		t.Errorf("it was sent: %+v", app)
	}
}

func TestWhatTheUserWroteThemselvesIsReusedWhereAIIsBanned(t *testing.T) {
	client, _ := formUser(t, "review", false, nil)
	services.From(client.Context()).Browser = nil
	services.From(client.Context()).Sites = formfill.Sites{Private: true}
	app := applyToForm(t, client)
	url := "/api/v1/applications/" + app.ID
	promise := formfill.Field{ID: "promise", Kind: "combo", Label: "I agree to use only my own words, without AI.", Required: true, Options: []string{"Yes", "No"}}
	linux := formfill.Field{ID: "linux", Kind: "long", Label: "Outline your experience with Linux", Required: true}
	golang := formfill.Field{ID: "go", Kind: "long", Label: "Outline your experience with Go", Required: true}
	name := formfill.Field{ID: "name", Kind: "text", Label: "Full name", Required: true}

	keep := func(label, value string, own bool) {
		client.PostJSON(url+"/sent-answers", map[string]any{"ownWords": own, "fields": []map[string]string{{"label": label, "kind": "long", "value": value}}}).AssertStatus(204)
	}
	keep(linux.Label, "I have run Debian servers since 2019.", true)
	keep(golang.Label, "Perhaps written by AI.", false)
	// Another application, so it's the earlier answers that are used...
	if _, err := db.Table("applications").WhereEq("id", app.ID).Update(client.Context(), db.Values{"draft": db.Raw(`replace(draft::text, '"id": "form-', '"id": "form-old')::jsonb`)}); err != nil {
		t.Fatal(err)
	}
	got := answersTo(t, client, url, name, promise, linux, golang)
	if got["linux"] != "I have run Debian servers since 2019." || got["go"] != "" || got["promise"] != "" {
		t.Errorf("answers = %v", got)
	}
}

func TestDraftsWaitingForTheUserDontUseUpTheLimit(t *testing.T) {
	client, user := autonomousUser(t, "autonomous")
	ctx := client.Context()
	settings := models.Settings{Autonomy: models.Autonomy{Level: "autonomous", DailyCap: 2}, WeeklyCap: 3}
	add := func(missing int, sent *time.Time, age time.Duration) {
		t.Helper()
		stage := "draft"
		if sent != nil {
			stage = "submitted"
		}
		app := models.Application{UserID: user.ID, Title: "Engineer", Company: "Acme", Channel: "form", Stage: stage, Missing: missing, UpdatedBy: "system", SubmittedAt: sent}
		if err := createAged(ctx, &app, date.Now(ctx).Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	want := func(n int, why string) {
		t.Helper()
		if left, err := actions.PrepareAllowance(ctx, user.ID, settings); err != nil || left != n {
			t.Errorf("%s: %d left (%v), want %d", why, left, err, n)
		}
	}
	for range 5 {
		add(1, nil, 48*time.Hour)
	}
	add(1, nil, 0)
	want(2, "waiting for the user")
	add(0, nil, 0)
	want(1, "one on its way")
	for range 4 {
		add(1, nil, 0)
	}
	want(0, "started three for each that may go")
}

func createAged(ctx context.Context, app *models.Application, at time.Time) error {
	if err := model.Create(ctx, app); err != nil {
		return err
	}
	_, err := db.Table("applications").WhereEq("id", app.ID).Update(ctx, db.Values{"created_at": at})

	return err
}
