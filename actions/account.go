package actions

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"app/mails"
	"app/models"
	"app/services"
	"app/support/apierror"
)

// Session is what the web app knows about the signed-in user.
type Session struct {
	User       SessionUser         `json:"user"`
	Onboarding SessionOnboarding   `json:"onboarding"`
	Grants     models.GoogleGrants `json:"grants"`
}

type SessionUser struct {
	ID        string  `json:"id"`
	Email     string  `json:"email"`
	Name      string  `json:"name"`
	AvatarURL *string `json:"avatarUrl"`
	Role      string  `json:"role"`
}

type SessionOnboarding struct {
	Completed bool `json:"completed"`
}

func SessionOf(user *models.User) Session {
	return Session{
		User:       SessionUser{ID: strconv.FormatInt(user.ID, 10), Email: user.Email, Name: user.Name, AvatarURL: user.AvatarURL, Role: cmp.Or(user.Role, "user")},
		Onboarding: SessionOnboarding{Completed: user.OnboardedAt != nil},
		Grants:     user.GoogleGrants.V,
	}
}

var (
	errInvalidToken = apierror.New(http.StatusBadRequest, "invalid_token", "This link isn't valid.")
	errTokenUsed    = apierror.New(http.StatusGone, "token_used", "This link has already been used.")
	errTokenExpired = apierror.New(http.StatusGone, "token_expired", "This link has expired.")
)

// SendAccountLink emails a fresh one-time link of kind to user. Earlier unused
// links of the same kind stop working.
func SendAccountLink(ctx context.Context, user *models.User, kind models.TokenKind) error {
	now := date.Now(ctx)
	_, err := model.Query[models.AccountToken]().
		WhereEq("email", user.Email).
		WhereEq("kind", kind).
		WhereNull("used_at").
		Update(ctx, db.Values{"used_at": now})
	if err != nil {
		return fmt.Errorf("retiring old %s links: %w", kind, err)
	}

	secret := make([]byte, 32)
	rand.Read(secret)
	plain := hex.EncodeToString(secret)
	lifetime := map[models.TokenKind]time.Duration{models.ActivationToken: 24 * time.Hour, models.ResetToken: time.Hour}[kind]

	token := models.AccountToken{Email: user.Email, Kind: kind, TokenHash: hashToken(plain), ExpiresAt: now.Add(lifetime)}
	if err := model.Create(ctx, &token); err != nil {
		return fmt.Errorf("storing %s link: %w", kind, err)
	}

	path := map[models.TokenKind]string{models.ActivationToken: "/activate", models.ResetToken: "/reset-password"}[kind]
	link := services.From(ctx).FrontendURL + path + "?token=" + plain

	return mail.To(mail.Addr(user.Email, user.Name)).Queue(ctx, mails.AccountLink{
		Name:    cmp.Or(user.Name, "there"),
		Link:    link,
		IsReset: kind == models.ResetToken,
	})
}

// SpendAccountLink checks a one-time link and marks it used. Errors carry the
// email the link was sent to, so the app can offer to send a new one.
func SpendAccountLink(ctx context.Context, plain string, kind models.TokenKind) (*models.AccountToken, error) {
	token, err := model.Query[models.AccountToken]().
		WhereEq("token_hash", hashToken(plain)).
		WhereEq("kind", kind).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, errInvalidToken
	}
	if err != nil {
		return nil, err
	}

	fields := map[string]string{"email": token.Email}
	if token.UsedAt != nil {
		return nil, errTokenUsed.With(fields)
	}
	if date.Now(ctx).After(token.ExpiresAt) {
		return nil, errTokenExpired.With(fields)
	}

	if err := model.Update(ctx, &token, db.Values{"used_at": date.Now(ctx)}); err != nil {
		return nil, err
	}

	return &token, nil
}

func hashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))

	return hex.EncodeToString(sum[:])
}

// WorkspaceOf returns the user's workspace, creating it on first use.
func WorkspaceOf(ctx context.Context, user *models.User) (*models.Workspace, error) {
	workspace, _, err := model.FirstOrCreate[models.Workspace](ctx, db.Values{"user_id": user.ID}, db.Values{})
	if err != nil {
		return nil, fmt.Errorf("loading workspace for user %d: %w", user.ID, err)
	}

	return &workspace, nil
}
