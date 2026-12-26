package feature_test

import (
	"errors"
	"strings"
	"testing"

	"app/services"
	"app/support/formfill"
	"app/support/jobsearch"
)

func TestTheUserCanHaveSomethingLookedUp(t *testing.T) {
	client, _ := formUser(t, "review", false, nil)
	services.From(client.Context()).Browser = nil
	services.From(client.Context()).Sites = formfill.Sites{Private: true}
	web := &fakeResearcher{}
	services.From(client.Context()).JobSearch = web
	app := applyToForm(t, client)
	linkAI(t, client, func(_, _ string) string { return `{"answers": {}}` })
	url := "/api/v1/applications/" + app.ID + "/lookups"
	chat := []map[string]string{{"by": "user", "text": "check how Gayaza High School ranks"}}

	client.PostJSON(url, map[string]any{"question": "Share evidence for your high school performance", "chat": chat}).AssertOK().
		AssertJSONPath("found", "Ranked 12th nationally in 2025 (UNEB).")
	if !strings.Contains(web.request, "Gayaza High School ranks") || !strings.Contains(web.request, "high school performance") {
		t.Errorf("request = %s", web.request)
	}

	// The user is told what went wrong, not "Server Error".
	web.fails = errors.New("down")
	client.PostJSON(url, map[string]any{"question": "Share evidence", "chat": chat}).AssertStatus(502).
		AssertJSONPath("error.message", "The search didn't work this time. Try again in a minute.")
	web.fails = jobsearch.ErrBusy
	client.PostJSON(url, map[string]any{"question": "Share evidence", "chat": chat}).AssertStatus(429)
	web.fails = jobsearch.ErrTooBig
	client.PostJSON(url, map[string]any{"question": "Share evidence", "chat": chat}).AssertStatus(503).AssertJSONPath("error.code", "lookup_too_big")

	web.request = ""
	client.PostJSON(url, map[string]any{"question": "National ID number", "chat": chat}).AssertStatus(422).AssertJSONPath("error.code", "private_question")
	if web.request != "" {
		t.Error("it searched for a private number")
	}
}
