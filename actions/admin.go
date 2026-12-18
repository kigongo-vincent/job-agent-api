package actions

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
	"app/services"
)

// EnsureAdmin creates the admin account (ADMIN_EMAIL, ADMIN_PASSWORD) when
// no account with that email exists yet. It never changes an existing
// account, so a password changed after the first start stays changed.
func EnsureAdmin(ctx context.Context) (created bool, err error) {
	email, password := services.From(ctx).Admin.Email, services.From(ctx).Admin.Password

	_, err = model.Query[models.User]().WhereEq("email", email).First(ctx)
	if err == nil || !db.IsNotFound(err) {
		return false, err
	}

	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return false, fmt.Errorf("hashing the admin password: %w", err)
	}
	now := date.Now(ctx)
	admin := models.User{Name: "Njia Admin", Email: email, Password: &hashed, Role: models.RoleAdmin, EmailVerifiedAt: &now, OnboardedAt: &now}
	if err := model.Create(ctx, &admin); err != nil {
		return false, fmt.Errorf("creating the admin account: %w", err)
	}

	return true, nil
}
