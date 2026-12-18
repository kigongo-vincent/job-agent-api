package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"app/actions"
	"app/models"
)

func draftApplication(t *testing.T, client *laraveltest.Client) models.Application {
	t.Helper()
	page := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()
	client.PostJSON("/api/v1/jobs/"+jobID(t, page, "Software Engineer")+"/apply", nil).AssertOK()
	apps := client.GetJSON("/api/v1/applications").AssertOK().JSON[[]models.Application]()
	if len(apps) != 1 {
		t.Fatalf("want one draft, got %d", len(apps))
	}

	return apps[0]
}

func TestACoverLetterIsWrittenPreviewedAndAttached(t *testing.T) {
	client, _ := onboardedUser(t, laraveltest.FakeDisk("local"))
	app := draftApplication(t, client)
	url := "/api/v1/applications/" + app.ID + "/cover-letter"

	draft := client.PostJSON(url, map[string]string{"tone": "formal"}).AssertOK().
		AssertJSONPath("coverLetter.source", "template").
		AssertJSONPath("coverLetter.tone", "formal").
		JSON[models.Draft]()
	letter := draft.CoverLetter
	if letter == nil || !strings.Contains(letter.Text, "Dear Hiring Manager,") || !strings.Contains(letter.Text, app.Company) || !strings.HasSuffix(letter.FileName, ".pdf") {
		t.Fatalf("letter=%+v", letter)
	}
	attached := false
	for _, d := range draft.Documents {
		attached = attached || (d.Kind == "cover_letter" && d.DocID != nil && *d.DocID == letter.DocID)
	}
	if !attached {
		t.Fatalf("the letter isn't attached: %+v", draft.Documents)
	}
	client.AssertDatabaseHas("documents", map[string]any{"id": letter.DocID, "kind": "cover_letter", "mime": "application/pdf", "hidden": true})
	if pdf := client.Get(url + "/pdf").AssertOK(); !strings.HasPrefix(pdf.Body, "%PDF-") {
		t.Fatal("the download isn't a PDF")
	}

	edited := client.PutJSON(url, map[string]string{"text": "Dear team,\n\nI'd love to join.\n\nThanks,\nAmina"}).AssertOK().
		AssertJSONPath("coverLetter.source", "edited").
		AssertJSONPath("coverLetter.tone", "formal").
		JSON[models.Draft]()
	if edited.CoverLetter.DocID == letter.DocID {
		t.Fatal("editing kept the old PDF")
	}
	client.AssertDatabaseMissing("documents", map[string]any{"id": letter.DocID, "deleted_at": nil})

	client.DeleteJSON(url).AssertOK().AssertJSONMissing("coverLetter")
	client.PostJSON(url, map[string]string{"tone": "loud"}).AssertStatus(422)
}

func TestCoverLettersUseTheAIProviderWhenSetUp(t *testing.T) {
	client, user := onboardedUser(t, laraveltest.FakeDisk("local"))
	ctx := client.Context()
	if _, err := actions.AISettingsOf(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("ai_settings").WhereEq("id", 1).Update(ctx, db.Values{"provider": "openai", "base_url": "https://api.groq.test/openai/v1", "model": "llama-3.3-70b"}); err != nil {
		t.Fatal(err)
	}
	fake := httpclienttest.New(client).Respond("api.groq.test/*", httpclienttest.JSON(chatAnswer("Dear Hiring Team,\n\nI build reliable Go services.\n\nKind regards,\nAmina")))
	app := draftApplication(t, client)

	client.PostJSON("/api/v1/applications/"+app.ID+"/cover-letter", nil).AssertOK().
		AssertJSONPath("coverLetter.source", "ai").
		AssertJSONPath("coverLetter.text", "Dear Hiring Team,\n\nI build reliable Go services.\n\nKind regards,\nAmina")
	fake.AssertSent(func(req *httpclienttest.Request) bool { return strings.Contains(string(req.Body), "Software Engineer") })
	client.AssertDatabaseHas("ai_usage", map[string]any{"user_id": user.ID, "feature": "cover_letter"})
}

func TestSentApplicationsGetNoNewCoverLetter(t *testing.T) {
	client, _ := onboardedUser(t, laraveltest.FakeDisk("local"))
	app := draftApplication(t, client)
	if _, err := db.Table("applications").WhereEq("id", app.ID).Update(client.Context(), db.Values{"stage": "submitted"}); err != nil {
		t.Fatal(err)
	}
	client.PostJSON("/api/v1/applications/"+app.ID+"/cover-letter", nil).AssertConflict().AssertJSONPath("error.code", "not_a_draft")
}
