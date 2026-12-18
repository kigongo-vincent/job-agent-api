package models

import (
	"time"

	"go.laravel.com/model"
)

// Feedback is a note a user sent from inside the app.
type Feedback struct {
	model.Model
	ID        string    `json:"id" db:",ulid"`
	UserID    *int64    `json:"-"`
	Kind      string    `json:"kind"`
	Message   string    `json:"message"`
	Page      *string   `json:"page"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Feedback) TableName() string {
	return "feedback"
}
