package feature_test

import (
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func adminClient(t *testing.T) (*laraveltest.Client, models.User) {
	t.Helper()
	client := tests.New(t).Seed("demo-jobs")
	admin, err := factories.User.Create(client.Context(), func(u *models.User) { u.Role = models.RoleAdmin })
	if err != nil {
		t.Fatal(err)
	}
	return client.ActingAs(&admin), admin
}

func TestTheServerCreatesTheAdminAccountOnce(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	created, err := actions.EnsureAdmin(ctx)
	if err != nil || !created {
		t.Fatalf("first start: created=%v err=%v", created, err)
	}
	admin, err := model.Query[models.User]().WhereEq("email", "admin@njia.it").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !admin.IsAdmin() || !admin.IsActivated() || admin.OnboardedAt == nil {
		t.Fatalf("admin = %+v", admin)
	}
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "admin@njia.it", "password": "Njia@2026"}).
		AssertOK().AssertJSONPath("user.role", "admin")

	if created, err := actions.EnsureAdmin(ctx); err != nil || created {
		t.Fatalf("second start: created=%v err=%v", created, err)
	}
}

func TestOnlyAdminsCanOpenTheConsole(t *testing.T) {
	client := tests.New(t)
	user, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/api/v1/admin/overview").AssertUnauthorized()
	client.ActingAs(&user).GetJSON("/api/v1/admin/overview").AssertForbidden()
}

func TestAdminsSeeTheOverview(t *testing.T) {
	client, _ := adminClient(t)
	client.GetJSON("/api/v1/admin/overview?days=7").AssertOK().
		AssertJSONPath("totals.users", 1.0).
		AssertJSONPath("totals.jobs", 9.0).
		AssertJSONCount("signups", 7)
	client.GetJSON("/api/v1/admin/system").AssertOK().AssertJSONPath("storage", "local")
}

func TestAdminsSuspendAndRestoreAccounts(t *testing.T) {
	client, admin := adminClient(t)
	user, err := factories.User.Create(client.Context(), func(u *models.User) { u.Name = "Brian Okello" })
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(user.ID, 10)

	client.GetJSON("/api/v1/admin/users?q=okello").AssertOK().AssertJSONPath("total", 1.0).AssertJSONPath("items.0.status", "active")
	client.PatchJSON("/api/v1/admin/users/"+id, map[string]any{"suspended": true}).AssertOK().AssertJSONPath("status", "suspended")
	client.GetJSON("/api/v1/admin/users?status=suspended").AssertOK().AssertJSONPath("total", 1.0)

	suspended, _ := model.Find[models.User](client.Context(), user.ID)
	client.ActingAs(&suspended).GetJSON("/api/v1/home/summary").AssertForbidden().AssertJSONPath("error.code", "account_suspended")

	client.ActingAs(&admin).PatchJSON("/api/v1/admin/users/"+id, map[string]any{"suspended": false, "role": "admin"}).
		AssertOK().AssertJSONPath("status", "active").AssertJSONPath("role", "admin")
	client.PatchJSON("/api/v1/admin/users/"+strconv.FormatInt(admin.ID, 10), map[string]any{"suspended": true}).AssertConflict()
	client.DeleteJSON("/api/v1/admin/users/" + strconv.FormatInt(admin.ID, 10)).AssertConflict()
	client.DeleteJSON("/api/v1/admin/users/" + id).AssertNoContent()
	if _, err := model.Find[models.User](client.Context(), user.ID); !db.IsNotFound(err) {
		t.Fatalf("user still there: %v", err)
	}
}

func TestAdminsManageCompaniesAndJobs(t *testing.T) {
	client, _ := adminClient(t)
	company := client.PostJSON("/api/v1/admin/companies", map[string]any{
		"name": "Acacia Labs", "industry": "Software", "size": "11–50", "headquarters": "Kampala", "verified": true,
	}).AssertCreated()
	companyID := company.JSON[map[string]any]()["id"].(string)

	job := client.PostJSON("/api/v1/admin/jobs", map[string]any{
		"companyId": companyID, "title": "Go Engineer", "location": "Kampala", "workMode": "hybrid", "source": "Admin",
		"channel": "email", "applyEmail": "jobs@acacia.example", "summary": "Build APIs.", "skills": []string{"Go", "PostgreSQL"},
	}).AssertCreated().AssertJSONPath("companyName", "Acacia Labs").AssertJSONPath("skills", []any{"Go", "PostgreSQL"})
	jobID := job.JSON[map[string]any]()["id"].(string)

	client.PostJSON("/api/v1/admin/jobs", map[string]any{"companyId": companyID, "title": "", "workMode": "space"}).AssertUnprocessable()
	client.GetJSON("/api/v1/admin/jobs?q=acacia").AssertOK().AssertJSONPath("total", 1.0)
	client.DeleteJSON("/api/v1/admin/companies/" + companyID).AssertConflict()
	client.DeleteJSON("/api/v1/admin/jobs/" + jobID).AssertNoContent()
	client.DeleteJSON("/api/v1/admin/companies/" + companyID).AssertNoContent()
}

func TestATestEmailGoesOutThroughGmail(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"GOOGLE_CLIENT_ID": "id", "GOOGLE_CLIENT_SECRET": "secret"}))
	google := httpclienttest.New(client).
		Respond("oauth2.googleapis.com/token", httpclienttest.JSON(map[string]any{"access_token": "fresh", "expires_in": 3600})).
		Respond("gmail.googleapis.com/*", httpclienttest.JSON(map[string]any{"id": "msg-1"})).
		Respond("www.googleapis.com/calendar/*", httpclienttest.JSON(map[string]any{"htmlLink": "https://calendar.example/e"}))
	user, err := factories.User.Create(client.Context(), func(u *models.User) {
		token := crypt.NewEncrypted(social.Token{Access: "stale", Refresh: "refresh", ExpiresAt: date.Now(client.Context()).Add(-1)})
		u.GoogleToken = &token
		u.GoogleGrants = db.NewJSON(models.GoogleGrants{GmailSend: true, Calendar: true})
	})
	if err != nil {
		t.Fatal(err)
	}
	authed := client.ActingAs(&user)

	authed.PostJSON("/api/v1/integrations/google/test-email", nil).AssertCreated().AssertJSONPath("to", user.Email)
	google.AssertSent(func(r *httpclienttest.Request) bool {
		return strings.Contains(r.URL, "messages/send") && r.Header.Get("Authorization") == "Bearer fresh"
	})

	authed.PostJSON("/api/v1/integrations/google/test-event", map[string]string{"invite": "friend@example.com"}).
		AssertCreated().AssertJSONPath("attendees", []any{user.Email, "friend@example.com"})
}

func TestTestSendsNeedTheGrant(t *testing.T) {
	client := tests.New(t)
	user, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&user).PostJSON("/api/v1/integrations/google/test-email", nil).AssertConflict().AssertJSONPath("error.code", "grant_missing")
}
