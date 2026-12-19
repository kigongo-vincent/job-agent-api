package feature_test

import (
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/jobs"
	"app/models"
)

func TestTheAgentRecordsEachStepOfItsWork(t *testing.T) {
	client, _ := gmailUser(t)
	queuetest.New(client)
	httpclienttest.New(client).
		Respond("gmail.googleapis.com/upload/*", httpclienttest.JSON(map[string]any{"id": "msg-1", "threadId": "thread-1"}))

	app := sentApplication(t, client)
	client.Attempt(jobs.SendApplication{ApplicationID: app.ID}).AssertSucceeded()

	client.GetJSON("/api/v1/agent/activities").AssertOK().
		AssertJSONPath("0.kind", "send").
		AssertJSONPath("0.status", "done").
		AssertJSONPath("0.applicationId", app.ID).
		AssertJSONPath("0.title", "Sending your application to Nile Health Systems").
		AssertJSONPath("0.steps.1.text", "Sending from your Gmail to jobs@nilehealth.example with 2 attachments").
		AssertJSONPath("0.steps.2.text", "Delivered to jobs@nilehealth.example").
		AssertJSONPath("1.kind", "draft").
		AssertJSONPath("1.status", "done").
		AssertJSONPath("1.applicationId", app.ID)
}

func TestAFailedSendShowsWhy(t *testing.T) {
	client, _ := gmailUser(t)
	queuetest.New(client)
	httpclienttest.New(client).Respond("gmail.googleapis.com/upload/*", httpclienttest.Status(500))

	app := sentApplication(t, client)
	client.Attempt(jobs.SendApplication{ApplicationID: app.ID})

	client.GetJSON("/api/v1/agent/activities").AssertOK().
		AssertJSONPath("0.kind", "send").
		AssertJSONPath("0.status", "failed").
		AssertJSONPath("0.steps.2.text", "Gmail didn't take it; trying again shortly")
}

func TestSigningInWithGoogleKeepsAccessGrantedEarlier(t *testing.T) {
	client, user := gmailUser(t)
	google := client.FakeSocial(social.Google, &social.Profile{
		Provider: "google", ID: "google-amina", Email: user.Email, EmailVerified: true,
		Token: social.Token{Access: "sign-in-only", Scopes: []string{"openid", "email", "profile"}},
	})

	google.Get("/api/v1/auth/google/start").AssertRedirect("https://social.fake/google/authorize")
	google.Get("/api/v1/auth/google/callback").AssertRedirect("http://localhost:5173/auth/callback")

	after, err := model.Find[models.User](client.Context(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !after.GoogleGrants.V.GmailSend || !after.GoogleGrants.V.GmailRead {
		t.Fatalf("signing in switched off Gmail access: %+v", after.GoogleGrants.V)
	}
}
