package feature_test

import (
	"context"
	"strings"
	"testing"

	"app/services"
	"app/support/ai"
	"app/support/formfill"
)

type fakeResearcher struct {
	fakeFinder
	asked int
	// request is the last thing it was asked to look up.
	request string
	// fails is what looking up runs into, if anything.
	fails error
}

func (f *fakeResearcher) About(_ context.Context, company, _ string) (string, ai.Usage, error) {
	f.asked++
	return company + " runs payments for schools.", ai.Usage{Model: "claude-opus-5-5", Input: 1_000, Output: 100, WebSearches: 1}, nil
}

func (f *fakeResearcher) LookUp(_ context.Context, request string) (string, ai.Usage, error) {
	f.request = request
	if f.fails != nil {
		return "", ai.Usage{}, f.fails
	}
	return "Ranked 12th nationally in 2025 (UNEB).", ai.Usage{Model: "claude-opus-5-5", Input: 1_000, Output: 100, WebSearches: 1}, nil
}

func TestAnswersAboutTheEmployerAreLookedUpOnce(t *testing.T) {
	client, _ := formUser(t, "review", false, nil)
	services.From(client.Context()).Browser = nil
	services.From(client.Context()).Sites = formfill.Sites{Private: true}
	web := &fakeResearcher{}
	services.From(client.Context()).JobSearch = web
	app := applyToForm(t, client)
	url := "/api/v1/applications/" + app.ID
	var prompt string
	linkAI(t, client, func(_, p string) string {
		prompt = p
		return `{"answers": {}}`
	})
	name := formfill.Field{ID: "name", Kind: "text", Label: "Full name", Required: true}

	answersTo(t, client, url, name, formfill.Field{ID: "go", Kind: "long", Label: "Describe a system you built", Required: true})
	if web.asked != 0 {
		t.Error("it searched for a question that isn't about the employer")
	}

	why := formfill.Field{ID: "why", Kind: "long", Label: "Why do you want to work here?", Required: true}
	answersTo(t, client, url, name, why)
	if !strings.Contains(prompt, "runs payments for schools") {
		t.Errorf("the AI wasn't told what was found: %s", prompt)
	}
	answersTo(t, client, url, name, why)
	if web.asked != 1 {
		t.Errorf("looked up %d times", web.asked)
	}
}
