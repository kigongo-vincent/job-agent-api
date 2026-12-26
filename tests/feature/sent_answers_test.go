package feature_test

import (
	"testing"

	"app/services"
	"app/support/formfill"
)

func TestWhatWasSentOnAFormIsNotAskedAgain(t *testing.T) {
	client, _ := formUser(t, "review", false, nil)
	services.From(client.Context()).Browser = nil
	services.From(client.Context()).Sites = formfill.Sites{Private: true}
	app := applyToForm(t, client)
	url := "/api/v1/applications/" + app.ID

	client.PostJSON(url+"/sent-answers", map[string]any{"fields": []map[string]string{
		{"label": "What is your notice period?", "kind": "text", "value": "One month"},
		{"label": "Will you require visa sponsorship?", "kind": "choice", "value": "No"},
		{"label": "Do you know anyone who works for us?", "kind": "text", "value": "Nobody"},
		{"label": "Why do you want this role?", "kind": "long", "value": "I like the team."},
		{"label": "National ID number", "kind": "text", "value": "CM123"},
	}}).AssertStatus(204)

	got := answersTo(t, client, url,
		formfill.Field{ID: "name", Kind: "text", Label: "Full name", Required: true},
		formfill.Field{ID: "notice", Kind: "text", Label: "Notice period", Required: true},
		formfill.Field{ID: "visa", Kind: "choice", Label: "Do you require visa sponsorship?", Required: true, Options: []string{"Yes", "No"}},
		formfill.Field{ID: "know", Kind: "text", Label: "Know anyone who works for us", Required: true},
		formfill.Field{ID: "id", Kind: "text", Label: "National ID number", Required: true},
	)
	if got["notice"] != "One month" || got["visa"] != "No" {
		t.Errorf("asked again: %v", got)
	}
	// It's the same employer, so what was about them still holds...
	if got["know"] != "Nobody" {
		t.Errorf("asked the same employer's question again: %v", got)
	}
	if got["id"] != "" {
		t.Errorf("kept an ID number: %v", got)
	}
}
