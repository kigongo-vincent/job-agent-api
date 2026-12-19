package feature_test

import (
	"testing"

	"app/tests"
)

func TestOnlyTheWebAppMaySendCookiesFromAnotherAddress(t *testing.T) {
	t.Setenv("FRONTEND_URL", "https://app.njia.test/")
	client := tests.New(t)

	client.WithHeader("Origin", "https://app.njia.test").GetJSON("/api/v1/auth/session").
		AssertHeader("Access-Control-Allow-Origin", "https://app.njia.test").
		AssertHeader("Access-Control-Allow-Credentials", "true")

	client.WithHeader("Origin", "https://evil.test").GetJSON("/api/v1/auth/session").
		AssertHeaderMissing("Access-Control-Allow-Origin")
}
