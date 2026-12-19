package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

type User struct {
	ID              int64                          `json:"id"`
	Name            string                         `json:"name"`
	Email           string                         `json:"email"`
	EmailVerifiedAt *time.Time                     `json:"email_verified_at"`
	Password        *string                        `json:"-"`
	RememberToken   *string                        `json:"-"`
	AvatarURL       *string                        `json:"avatar_url"`
	Provider        *social.Provider               `json:"-"`
	ProviderID      *string                        `json:"-"`
	GoogleToken     *crypt.Encrypted[social.Token] `json:"-"`
	GoogleGrants    db.JSON[GoogleGrants]          `json:"-"`
	// GoogleOff names the grants the user switched off in Njia. Google may still
	// list them on the next sign-in; they stay off until switched on here.
	GoogleOff     db.JSON[[]string] `json:"-" db:",default"`
	OnboardedAt   *time.Time        `json:"onboarded_at"`
	Role          string            `json:"role" db:",default"`
	SuspendedAt   *time.Time        `json:"suspended_at"`
	LastSeenAt    *time.Time        `json:"last_seen_at"`
	AICapCents    *int              `json:"-"`
	DriveFolderID *string           `json:"-"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// GoogleGrants records which optional Google scopes the user has granted.
type GoogleGrants struct {
	GmailSend bool `json:"gmailSend"`
	GmailRead bool `json:"gmailRead"`
	Drive     bool `json:"drive"`
	Calendar  bool `json:"calendar"`
}

// Any reports whether at least one scope is granted.
func (g GoogleGrants) Any() bool { return g != GoogleGrants{} }

// All reports whether every scope the agent can use is granted.
func (g GoogleGrants) All() bool { return g.GmailSend && g.GmailRead && g.Drive && g.Calendar }

var _ auth.Authenticatable = User{}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	if u.Password == nil {
		return ""
	}

	return *u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

// IsActivated reports whether the user has proven they own their email address.
func (u User) IsActivated() bool {
	return u.EmailVerifiedAt != nil
}

// RoleAdmin can open the admin console.
const RoleAdmin = "admin"

func (u User) IsAdmin() bool {
	return u.Role == RoleAdmin
}

func (u User) IsSuspended() bool {
	return u.SuspendedAt != nil
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
