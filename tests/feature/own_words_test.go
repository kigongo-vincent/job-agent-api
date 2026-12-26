package feature_test

import (
	"slices"
	"testing"

	"app/services"
	"app/support/formfill"
)

func TestAFormThatBansAIIsLeftToTheUser(t *testing.T) {
	client, _ := formUser(t, "review", false, nil)
	services.From(client.Context()).Browser = nil
	services.From(client.Context()).Sites = formfill.Sites{Private: true}
	app := applyToForm(t, client)
	linkAI(t, client, func(_, _ string) string {
		t.Error("it asked the AI")
		return `{"answers": {}}`
	})
	url := "/api/v1/applications/" + app.ID + "/form-answers"
	fields := []formfill.Field{
		{ID: "name", Kind: "text", Label: "Full name", Required: true},
		{ID: "promise", Kind: "combo", Label: "During this application process I agree to use only my own words. I understand that plagiarism, the use of AI or other generated content will disqualify my application.", Required: true, Options: []string{"Yes", "No"}},
		{ID: "why", Kind: "long", Label: "Why do you want to work here?", Required: true},
		{ID: "people", Kind: "combo", Label: "Please indicate your nationality", Required: true, Options: []string{"British", "Kenyan", "Ugandan"}},
	}
	for _, auto := range []bool{false, true} {
		got := client.PostJSON(url, map[string]any{"url": "https://acme.example/apply", "title": "Apply", "submit": "go", "auto": auto, "fields": fields}).AssertOK().JSON[formAnswers]()
		if !auto && !slices.Equal(got.Yours, []string{"name", "promise", "why"}) {
			t.Errorf("left to the user: %v", got.Yours)
		}
		for _, a := range got.Answers {
			if a.ID == "promise" || a.ID == "why" || a.ID == "people" && a.Value != "Ugandan" {
				t.Errorf("auto %v: answered %s with %q", auto, a.ID, a.Value)
			}
		}
	}
}
