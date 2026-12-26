package feature_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/webtest"

	"app/services"
	"app/support/formfill"
)

type formAnswers struct {
	Answers []formfill.Answer `json:"answers"`
	Left    []string          `json:"left"`
	Yours   []string          `json:"yours"`
}

func TestAFormIsFilledInTheUsersOwnBrowser(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, "/open", http.StatusFound)
		}
		if r.URL.Path == "/shut" {
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		}
	}))
	defer site.Close()
	form := employerForm(salary, motivation).form
	client, _ := formUser(t, "review", false, nil)
	// No browser on the server...
	services.From(client.Context()).Browser = nil
	services.From(client.Context()).Sites = formfill.Sites{Private: true}
	asked := 0
	linkAI(t, client, func(system, _ string) string {
		if strings.Contains(system, "job application form") {
			asked++
			return `{"answers": {"why": "I have run Go services for three years."}}`
		}
		return "not a letter"
	})
	app := applyToForm(t, client)
	url := "/api/v1/applications/" + app.ID

	at := func(address string) map[string]any {
		if _, err := db.Table("applications").WhereEq("id", app.ID).Update(client.Context(), db.Values{"draft": db.Raw("jsonb_set(draft::jsonb, '{applyUrl}', to_jsonb('" + address + "'::text))")}); err != nil {
			t.Fatal(err)
		}
		return client.GetJSON(url + "/form-page").AssertOK().JSON[map[string]any]()
	}
	if page := at("https://www.linkedin.com/jobs/1"); page["framed"] != false || page["fillable"] != false {
		t.Errorf("LinkedIn: %v", page)
	}
	if page := at(site.URL + "/shut"); page["framed"] != false || page["fillable"] != true {
		t.Errorf("a site that refuses: %v", page)
	}
	page := at(site.URL + "/moved")
	client.GetJSON(url+"/draft").AssertOK().AssertJSONPath("applyUrl", site.URL+"/open")
	page = at(site.URL + "/open")
	if page["framed"] != true || page["advert"] != false || page["url"] != site.URL+"/open" {
		t.Errorf("a site that allows it: %v", page)
	}
	file := page["files"].([]any)[0].(map[string]any)
	client.Get("/api/v1/documents/" + file["id"].(string) + "/file").AssertOK()
	client.Get("/api/v1/documents/nope/file").AssertStatus(404)
	if first := page["details"].([]any)[0].(map[string]any); first["label"] != "Full name" || first["answer"] != "Amina Nakato" {
		t.Errorf("details = %v", page["details"])
	}

	form.URL = site.URL + "/open"
	// The user typed this one already...
	form.Fields[1].Value = "Namutebi"
	got := client.PostJSON(url+"/form-answers", form).AssertOK().JSON[formAnswers]()
	values := map[string]string{}
	for _, a := range got.Answers {
		values[a.ID] = a.Value
		if a.File != nil {
			values[a.ID] = a.File.Name
			if len(a.File.Data) == 0 {
				t.Error("the CV is empty")
			}
		}
	}
	if values["first"] != "Amina" || values["cv"] != "cv.pdf" || values["country"] != "Uganda" || values["why"] == "" {
		t.Errorf("answers = %v", values)
	}
	if _, ok := values["last"]; ok {
		t.Error("it replaced what the user typed")
	}
	if len(got.Left) != 1 || got.Left[0] != "Expected salary" {
		t.Errorf("left = %v", got.Left)
	}

	// Filling the page again doesn't pay for AI again...
	client.PostJSON(url+"/form-answers", form).AssertOK()
	if asked != 1 {
		t.Errorf("asked the AI %d times", asked)
	}
	app, _ = applicationTo(t, client, "DevOps Engineer")
	if app.Stage != "draft" || app.Missing != 0 {
		t.Errorf("the draft changed: %+v", app)
	}

	form.URL = "https://www.linkedin.com/jobs/1"
	client.PostJSON(url+"/form-answers", form).AssertStatus(422)
	form.URL, form.Password = site.URL+"/open", true
	client.PostJSON(url+"/form-answers", form).AssertStatus(422)
	form.Password = false
	client.PostJSON(url+"/send", nil).AssertOK()
	client.PostJSON(url+"/form-answers", form).AssertStatus(409)
}

func TestAFormSentByTheExtensionIsNeverSentTwice(t *testing.T) {
	client, _ := formUser(t, "review", false, nil)
	services.From(client.Context()).Browser = nil
	services.From(client.Context()).Sites = formfill.Sites{Private: true}
	app := applyToForm(t, client)
	url := "/api/v1/applications/" + app.ID
	outcome := func(status, reason string) *webtest.Response {
		return client.PostJSON(url+"/form-outcomes", map[string]string{"status": status, "reason": reason, "url": "https://acme.example/apply"})
	}

	client.GetJSON(url+"/form-page").AssertOK().AssertJSONPath("maybeSent", false)
	outcome("sent", "").AssertStatus(409)
	outcome("ready", "").AssertStatus(422)

	// Claimed right before the click. A second try is refused, even if the browser closed...
	outcome("unsure", "").AssertOK().AssertJSONPath("stage", "draft")
	outcome("unsure", "").AssertStatus(409).AssertJSONPath("error.code", "form_maybe_sent")
	client.GetJSON(url+"/form-page").AssertOK().AssertJSONPath("maybeSent", true)

	// Their site turned it back, so it can be tried again.
	outcome("blocked", "Their form says: Phone is invalid").AssertOK()
	client.GetJSON(url+"/draft").AssertOK().AssertJSONPath("form.reason", "Their form says: Phone is invalid")
	outcome("unsure", "").AssertOK()
	outcome("sent", "").AssertOK().AssertJSONPath("stage", "submitted")
	outcome("unsure", "").AssertStatus(409)
}
