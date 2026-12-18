package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/tests"
)

func TestAGuestHasNoSession(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/v1/auth/session").
		AssertStatus(401).
		AssertJSONPath("error.code", "unauthorized")
}

func TestSigningUpEmailsAnActivationLinkThatSignsTheUserIn(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)

	client.PostJSON("/api/v1/auth/register", map[string]any{"name": "Amina", "email": "Amina@Example.com", "password": "correct-horse"}).
		AssertCreated().
		AssertJSONPath("email", "amina@example.com")

	client.PostJSON("/api/v1/auth/login", map[string]any{"email": "amina@example.com", "password": "correct-horse"}).
		AssertStatus(403).
		AssertJSONPath("error.code", "not_activated").
		AssertJSONPath("error.fields.email", "amina@example.com")

	token := linkToken(t, emails)
	client.PostJSON("/api/v1/auth/activate", map[string]any{"token": token}).
		AssertOK().
		AssertJSONPath("user.email", "amina@example.com").
		AssertJSONPath("onboarding.completed", false).
		AssertAuthenticated()

	client.PostJSON("/api/v1/auth/activate", map[string]any{"token": token}).
		AssertStatus(410).
		AssertJSONPath("error.code", "token_used")
}

func TestAnActivatedEmailCantBeRegisteredAgain(t *testing.T) {
	client := tests.New(t)
	user, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.PostJSON("/api/v1/auth/register", map[string]any{"name": "Someone", "email": user.Email, "password": "another-password"}).
		AssertStatus(409).
		AssertJSONPath("error.code", "email_taken")
}

func TestAWrongPasswordIsRefusedWithoutSayingWhichPartWasWrong(t *testing.T) {
	client := tests.New(t)
	user, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.PostJSON("/api/v1/auth/login", map[string]any{"email": user.Email, "password": "not-it"}).
		AssertStatus(401).
		AssertJSONPath("error.code", "invalid_credentials")
	client.PostJSON("/api/v1/auth/login", map[string]any{"email": "nobody@example.com", "password": "not-it"}).
		AssertStatus(401).
		AssertJSONPath("error.code", "invalid_credentials").
		AssertGuest()
}

func TestTheRightPasswordSignsInAndLogoutSignsOut(t *testing.T) {
	client := tests.New(t)
	user, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.PostJSON("/api/v1/auth/login", map[string]any{"email": user.Email, "password": "password"}).
		AssertOK().
		AssertJSONPath("user.email", user.Email)
	client.GetJSON("/api/v1/auth/session").AssertOK()

	client.PostJSON("/api/v1/auth/logout", nil).AssertNoContent()
	client.GetJSON("/api/v1/auth/session").AssertStatus(401)
}

func TestAResetLinkSetsANewPasswordAndExpiresAfterAnHour(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	user, err := factories.User.State(factories.Unverified).Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.PostJSON("/api/v1/auth/forgot-password", map[string]any{"email": user.Email}).AssertStatus(202)
	client.PostJSON("/api/v1/auth/forgot-password", map[string]any{"email": "nobody@example.com"}).AssertStatus(202)
	token := linkToken(t, emails)

	client.PostJSON("/api/v1/auth/reset-password", map[string]any{"token": token, "password": "brand-new-pass"}).AssertNoContent()
	client.PostJSON("/api/v1/auth/login", map[string]any{"email": user.Email, "password": "brand-new-pass"}).AssertOK()

	client.PostJSON("/api/v1/auth/forgot-password", map[string]any{"email": user.Email}).AssertStatus(202)
	late := linkToken(t, emails)
	client.Travel(2 * time.Hour)
	client.PostJSON("/api/v1/auth/reset-password", map[string]any{"token": late, "password": "too-late-now"}).
		AssertStatus(410).
		AssertJSONPath("error.code", "token_expired")
}

func TestValidationErrorsUseTheAppsErrorShape(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/api/v1/auth/register", map[string]any{"name": "", "email": "not-an-email", "password": "short"}).
		AssertStatus(422).
		AssertJSONPath("error.code", "invalid").
		AssertJSONPathWhere("error.fields.email", func(message string) bool { return message != "" }).
		AssertJSONPathWhere("error.fields.password", func(message string) bool { return message != "" })
}

func TestSignedInRoutesRefuseGuests(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/v1/jobs").AssertStatus(401).AssertJSONPath("error.code", "unauthorized")
}
