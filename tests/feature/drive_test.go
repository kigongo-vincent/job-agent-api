package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func driveUser(t *testing.T, env map[string]string) (*laraveltest.Client, models.User) {
	t.Helper()
	vars := map[string]string{"GOOGLE_CLIENT_ID": "123456-abc.apps.googleusercontent.com", "GOOGLE_CLIENT_SECRET": "secret"}
	for k, v := range env {
		vars[k] = v
	}
	client := tests.New(t, laraveltest.Env(vars), laraveltest.FakeDisk("local"))
	user, err := factories.User.Create(client.Context(), func(u *models.User) {
		token := crypt.NewEncrypted(social.Token{Access: "live", Refresh: "r", ExpiresAt: date.Now(client.Context()).Add(3600e9)})
		u.GoogleToken = &token
		u.GoogleGrants = db.NewJSON(models.GoogleGrants{Drive: true})
	})
	if err != nil {
		t.Fatal(err)
	}

	return client.ActingAs(&user), user
}

func TestThePickerGetsConfigButNeverTheToken(t *testing.T) {
	client, _ := driveUser(t, map[string]string{"GOOGLE_PICKER_API_KEY": "browser-key"})
	res := client.GetJSON("/api/v1/integrations/google/picker").AssertOK().
		AssertJSONPath("appId", "123456").AssertJSONPath("apiKey", "browser-key")
	if strings.Contains(res.Body, "live") {
		t.Fatal("the picker config leaked the stored access token")
	}
}

func TestPickedDriveFilesBecomeDocuments(t *testing.T) {
	client, user := driveUser(t, nil)
	httpclienttest.New(client).
		Respond("www.googleapis.com/drive/v3/files/doc-1/export*", httpclienttest.Text("%PDF-1.4 exported")).
		Respond("www.googleapis.com/drive/v3/files/doc-1*", httpclienttest.JSON(map[string]any{"id": "doc-1", "name": "My CV", "mimeType": "application/vnd.google-apps.document", "webViewLink": "https://docs.google.com/d/doc-1"})).
		Respond("www.googleapis.com/drive/v3/files/folder-1*", httpclienttest.JSON(map[string]any{"id": "folder-1", "name": "Stuff", "mimeType": "application/vnd.google-apps.folder"}))

	client.PostJSON("/api/v1/documents/drive", map[string]any{"fileIds": []string{"doc-1"}, "kind": "cv"}).
		AssertCreated().AssertJSONPath("0.fileName", "My CV.pdf").AssertJSONPath("0.driveLink", "https://docs.google.com/d/doc-1")
	client.AssertDatabaseHas("documents", map[string]any{"user_id": user.ID, "kind": "cv", "drive_file_id": "doc-1", "mime": "application/pdf"})

	client.PostJSON("/api/v1/documents/drive", map[string]any{"fileIds": []string{"folder-1"}, "kind": "other"}).AssertStatus(422).AssertJSONPath("error.code", "unsupported_file")
}

func TestDocumentsSaveIntoANjiaFolderInDrive(t *testing.T) {
	client, user := driveUser(t, nil)
	drive := httpclienttest.New(client).
		Respond("www.googleapis.com/upload/drive/*", httpclienttest.JSON(map[string]any{"id": "file-9", "webViewLink": "https://drive.google.com/file/d/file-9"})).
		Respond("www.googleapis.com/drive/v3/files*", httpclienttest.JSON(map[string]any{"id": "folder-9", "name": "Njia"}))

	doc := client.Upload("/api/v1/documents", map[string][]string{"kind": {"cv"}}, webtest.File{Field: "file", Name: "cv.pdf", Content: pdf}).AssertCreated().JSON[models.Document]()
	client.PostJSON("/api/v1/documents/"+doc.ID+"/drive", nil).AssertCreated().AssertJSONPath("driveLink", "https://drive.google.com/file/d/file-9")

	drive.AssertSent(func(r *httpclienttest.Request) bool {
		return strings.Contains(r.URL, "upload/drive") && strings.Contains(string(r.Body), `"parents":["folder-9"]`)
	})
	fresh, err := model.Find[models.User](client.Context(), user.ID)
	if err != nil || fresh.DriveFolderID == nil || *fresh.DriveFolderID != "folder-9" {
		t.Fatalf("folder not remembered: %v %v", fresh.DriveFolderID, err)
	}
}

func TestDriveNeedsTheGrant(t *testing.T) {
	client := tests.New(t)
	user, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&user).PostJSON("/api/v1/documents/drive", map[string]any{"fileIds": []string{"x"}, "kind": "cv"}).AssertConflict().AssertJSONPath("error.code", "grant_missing")
}

func TestThePickerReusesDriveAccessWithoutExposingGmail(t *testing.T) {
	const driveScope = "https://www.googleapis.com/auth/drive.file"
	for name, c := range map[string]struct{ scope, want string }{
		"drive only":  {driveScope, "drive-only"},
		"more access": {driveScope + " https://www.googleapis.com/auth/gmail.send", ""},
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := driveUser(t, nil)
			google := httpclienttest.New(client).
				Respond("oauth2.googleapis.com/token", httpclienttest.JSON(map[string]any{"access_token": "drive-only", "expires_in": 3599, "scope": c.scope}))

			client.PostJSON("/api/v1/integrations/google/picker/token", nil).AssertOK().AssertJSONPath("value", c.want)
			google.AssertSent(func(r *httpclienttest.Request) bool { return strings.Contains(string(r.Body), "drive.file") })
		})
	}
}

func TestOnboardingStartsFromACVInDrive(t *testing.T) {
	client, user := driveUser(t, nil)
	httpclienttest.New(client).
		Respond("www.googleapis.com/drive/v3/files/cv-1?alt=media*", httpclienttest.Text(string(pdf))).
		Respond("www.googleapis.com/drive/v3/files/cv-1*", httpclienttest.JSON(map[string]any{"id": "cv-1", "name": "Amina.pdf", "mimeType": "application/pdf", "webViewLink": "https://drive.google.com/cv-1"})).
		Respond("www.googleapis.com/drive/v3/files/photo?alt=media*", httpclienttest.Text("png")).
		Respond("www.googleapis.com/drive/v3/files/photo*", httpclienttest.JSON(map[string]any{"id": "photo", "name": "me.png", "mimeType": "image/png"}))

	client.PostJSON("/api/v1/onboarding/cv/drive", map[string]string{"fileId": "photo"}).AssertStatus(422).AssertJSONPath("error.code", "unsupported_file")
	client.PostJSON("/api/v1/onboarding/cv/drive", map[string]string{"fileId": "cv-1"}).
		AssertOK().AssertJSONPath("step", "profile").AssertJSONPath("profile.source", "cv")
	client.AssertDatabaseHas("documents", map[string]any{"user_id": user.ID, "kind": "cv", "file_name": "Amina.pdf", "drive_file_id": "cv-1"})
}
