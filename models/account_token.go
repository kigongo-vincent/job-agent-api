package models

import (
	"time"

	"go.laravel.com/model"
)

// TokenKind says what a one-time emailed link does.
type TokenKind string

const (
	ActivationToken TokenKind = "activate"
	ResetToken      TokenKind = "reset"
)

// AccountToken is a one-time link sent by email. Only a hash of the token is stored.
type AccountToken struct {
	model.Model
	ID        string     `json:"id" db:",ulid"`
	Email     string     `json:"email"`
	Kind      TokenKind  `json:"kind"`
	TokenHash string     `json:"-"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}
