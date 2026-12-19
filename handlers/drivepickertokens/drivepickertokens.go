// Package drivepickertokens hands the Google Picker a short-lived token that
// can only open files the user picks, so it doesn't ask for Drive access again.
package drivepickertokens

import (
	"log/slog"

	"go.laravel.com/web"

	"app/models"
	"app/support/google"
)

type Token struct {
	// Value is empty when Google wouldn't issue one; the web app then asks
	// Google itself.
	Value     string `json:"value"`
	ExpiresIn int    `json:"expiresIn"`
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if !user.GoogleGrants.V.Drive {
		return web.JSON(Token{})
	}
	value, expiresIn, err := google.DriveOnlyToken(r, user)
	if err != nil {
		slog.WarnContext(r, "No Drive-only token for the picker.", "error", err)
		return web.JSON(Token{})
	}

	return web.JSON(Token{Value: value, ExpiresIn: expiresIn})
}
