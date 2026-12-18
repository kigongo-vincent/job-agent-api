// Package drivepicker gives the web app what the Google Picker needs. It never
// hands out the user's stored token: the browser asks Google for its own
// Drive-only token with this client ID.
package drivepicker

import (
	"net/http"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/web"

	"app/actions"
	"app/support/apierror"
)

var errNotConfigured = apierror.New(http.StatusServiceUnavailable, "drive_not_configured", "Google Drive isn't set up on this server yet.")

type Config struct {
	ClientID string `json:"clientId"`
	APIKey   string `json:"apiKey"`
	// AppID is the Cloud project number, which grants Njia access to the
	// files people pick.
	AppID string `json:"appId"`
}

func Show(r *web.Request) *web.Response {
	google := config.From(r).Social.Google
	key, err := actions.Secret(r, actions.SecretPickerKey)
	if err != nil {
		return web.Fail(err)
	}
	if google == nil || key == "" {
		return web.Fail(errNotConfigured)
	}
	appID, _, _ := strings.Cut(google.ClientID, "-")

	return web.JSON(Config{ClientID: google.ClientID, APIKey: key, AppID: appID})
}
