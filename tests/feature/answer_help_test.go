package feature_test

import (
	"strings"
	"testing"

	"app/services"
	"app/support/formfill"
)

func TestTheQuestionsLeftAreAnsweredFromAChat(t *testing.T) {
	client, _ := formUser(t, "review", false, nil)
	services.From(client.Context()).Browser = nil
	services.From(client.Context()).Sites = formfill.Sites{Private: true}
	app := applyToForm(t, client)
	url := "/api/v1/applications/" + app.ID + "/answer-help"
	asked := 0
	linkAI(t, client, func(_, prompt string) string {
		asked++
		if !strings.Contains(prompt, "fixed slow deploys") || strings.Contains(prompt, "National ID") {
			t.Errorf("prompt = %s", prompt)
		}
		return `{"reply": "How much faster did they get?", "answers": {"improved": "I made our deploys faster.", "shift": "Nights"}}`
	})
	ask := map[string]any{
		"fields": []formfill.Field{
			{ID: "improved", Kind: "long", Label: "Describe something you improved", Required: true},
			{ID: "shift", Kind: "choice", Label: "Which shift suits you?", Required: true, Options: []string{"Days", "Nights"}, Refs: []string{"s1", "s2"}},
			{ID: "id", Kind: "text", Label: "National ID number", Required: true},
		},
		"chat": []map[string]string{{"by": "user", "text": "fixed slow deploys, and nights are fine"}},
	}

	client.PostJSON(url, ask).AssertOK().
		AssertJSONPath("reply", "How much faster did they get?").
		AssertJSONPath("answers.0.value", "I made our deploys faster.").
		AssertJSONPath("answers.1.ref", "s2")

	// Naming one of the options needs no AI.
	client.PostJSON(url, map[string]any{
		"fields": ask["fields"].([]formfill.Field)[1:2],
		"chat":   []map[string]string{{"by": "njia", "text": "Which shift suits you?"}, {"by": "user", "text": "nights"}},
	}).AssertOK().AssertJSONPath("answers.0.value", "Nights").AssertJSONPath("answers.0.ref", "s2")

	// Nobody but the user writes prose for a form that bans AI...
	ask["ownWords"] = true
	ask["fields"] = ask["fields"].([]formfill.Field)[:1]
	client.PostJSON(url, ask).AssertStatus(422).AssertJSONPath("error.code", "nothing_to_help")
	if asked != 1 {
		t.Errorf("asked the AI %d times", asked)
	}
}
