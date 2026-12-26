package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"app/jobs"
	"app/services"
	"app/support/formfill"
	"app/support/jobfeeds"
)

func pointAt(t *testing.T, client *laraveltest.Client, id, address string) {
	t.Helper()
	if _, err := db.Table("applications").WhereEq("id", id).Update(client.Context(), db.Values{"draft": db.Raw("jsonb_set(draft::jsonb, '{applyUrl}', to_jsonb('" + address + "'::text))")}); err != nil {
		t.Fatal(err)
	}
}

func TestALinkToAnAdvertThatWantsAnEmailBecomesOne(t *testing.T) {
	client, _ := formUser(t, "review", false, nil)
	services.From(client.Context()).Browser = nil
	services.From(client.Context()).Sites = formfill.Sites{Private: true}
	app := applyToForm(t, client)
	company := app.Company
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := company
		if r.URL.Path == "/other" {
			name = "Someone Else"
		}
		advert, _ := json.Marshal(map[string]any{
			"@type": "JobPosting", "title": "DevOps Engineer", "hiringOrganization": map[string]any{"name": name},
			"description": "About us\nWe ship.\nHow to apply\nSend a short note + GitHub (or portfolio) link to: hiring@acme.example\nSubject: DevOps - [Your Name]",
		})
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<script type="application/ld+json">` + string(advert) + `</script>`))
	}))
	defer site.Close()
	url := "/api/v1/applications/" + app.ID

	// Another company's advert says nothing about this one.
	pointAt(t, client, app.ID, site.URL+"/other")
	client.GetJSON(url+"/form-page").AssertOK().AssertJSONPath("emailed", false)

	pointAt(t, client, app.ID, site.URL+"/job")
	client.GetJSON(url+"/form-page").AssertOK().AssertJSONPath("emailed", true)
	draft := client.GetJSON(url + "/draft").AssertOK()
	draft.AssertJSONPath("to", "hiring@acme.example").AssertJSONPath("subject", "DevOps - Amina Nakato").AssertJSONPath("channel", "email")
	app, _ = applicationTo(t, client, "DevOps Engineer")
	if app.Channel != "email" || app.Stage != "draft" || app.Missing == 0 {
		t.Errorf("it should wait for the user as an email: %+v", app)
	}
	// It's no longer a form.
	client.GetJSON(url + "/form-page").AssertStatus(404)
	posting, err := db.Table("job_postings").WhereEq("id", *app.JobPostingID).Pluck[string](client.Context(), "apply_email")
	if err != nil || len(posting) != 1 || posting[0] != "hiring@acme.example" {
		t.Errorf("the next applicant isn't helped: %v %v", posting, err)
	}
}

func TestABoardsAdvertLeadsToTheEmployersOwnForm(t *testing.T) {
	client, _ := formUser(t, "review", false, nil)
	services.From(client.Context()).Browser = nil
	app := applyToForm(t, client)
	slug := strings.ToLower(strings.ReplaceAll(app.Company, " ", ""))
	httpclienttest.New(client).
		Respond("boards-api.greenhouse.io/v1/boards/"+slug+"/jobs", httpclienttest.JSON(map[string]any{"jobs": []any{
			map[string]any{"id": 7, "title": app.Title + " (Remote)", "absolute_url": "https://acme.example/careers?gh_jid=7", "location": map[string]any{"name": "Remote, EMEA"}},
			map[string]any{"id": 8, "title": "Other", "absolute_url": "https://job-boards.greenhouse.io/acme/jobs/8"},
			map[string]any{"id": 9, "title": "Twin", "absolute_url": "https://job-boards.greenhouse.io/acme/jobs/9", "location": map[string]any{"name": "Nairobi, Kenya"}},
			map[string]any{"id": 10, "title": "Twin", "absolute_url": "https://job-boards.greenhouse.io/acme/jobs/10", "location": map[string]any{"name": "Kampala, Uganda"}},
		}})).
		Respond("*", httpclienttest.Status(404))
	ctx := client.Context()
	for _, c := range []struct{ title, where, want string }{
		{"Other", "", "https://job-boards.greenhouse.io/acme/jobs/8"},
		{"Twin", "Remote · Uganda", "https://job-boards.greenhouse.io/acme/jobs/10"},
		// Not clear which, so neither.
		{"Twin", "Remote", ""},
		{"Missing", "", ""},
	} {
		if got := jobfeeds.EmployersForm(ctx, app.Company+" Ltd", c.title, c.where); got != c.want {
			t.Errorf("%s in %q: got %q, want %q", c.title, c.where, got, c.want)
		}
	}

	// The port keeps this off the real site.
	pointAt(t, client, app.ID, "https://himalayas.app:1/jobs/x")
	client.Attempt(jobs.FindForm{ApplicationID: app.ID}).AssertSucceeded()
	client.GetJSON("/api/v1/applications/"+app.ID+"/draft").AssertOK().
		AssertJSONPath("applyUrl", "https://boards.greenhouse.io/embed/job_app?for="+slug+"&token=7")

	// One that never arrived is looked up again once the user says so.
	url := "/api/v1/applications/" + app.ID
	pointAt(t, client, app.ID, "https://www.brightermonday.co.ug:1/listings/x")
	client.PostJSON(url+"/form-outcomes", map[string]string{"status": "unsure"}).AssertOK()
	client.GetJSON(url+"/form-page").AssertOK().AssertJSONPath("maybeSent", true).AssertJSONPath("advert", true)
	client.PostJSON(url+"/form-outcomes", map[string]string{"status": "blocked", "reason": "You said it didn’t arrive."}).AssertOK()
	client.GetJSON(url+"/form-page").AssertOK().AssertJSONPath("maybeSent", false).
		AssertJSONPath("url", "https://boards.greenhouse.io/embed/job_app?for="+slug+"&token=7")
}
