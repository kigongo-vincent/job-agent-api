package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Competencies are the themes a STAR story can show.
var Competencies = []string{"leadership", "teamwork", "conflict", "failure", "impact"}

type Interview struct {
	model.Model
	ID              string                   `json:"id" db:",ulid"`
	UserID          int64                    `json:"-"`
	ApplicationID   *string                  `json:"-"`
	Title           string                   `json:"title"`
	Company         string                   `json:"company"`
	Round           string                   `json:"round"`
	At              time.Time                `json:"at"`
	Location        string                   `json:"location"`
	Checklist       db.JSON[[]ChecklistItem] `json:"checklist"`
	LikelyQuestions db.JSON[[]string]        `json:"likelyQuestions"`
	CreatedAt       time.Time                `json:"-"`
	UpdatedAt       time.Time                `json:"-"`
}

type ChecklistItem struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Done  bool   `json:"done"`
}

// Story is a reusable STAR answer for behavioural questions.
type Story struct {
	model.Model
	ID         string    `json:"id" db:",ulid"`
	UserID     int64     `json:"-"`
	Title      string    `json:"title"`
	Competency string    `json:"competency"`
	Situation  string    `json:"situation"`
	Action     string    `json:"action"`
	Result     string    `json:"result"`
	CreatedAt  time.Time `json:"-"`
	UpdatedAt  time.Time `json:"-"`
}

// Topic is something the user means to study before interviews.
type Topic struct {
	model.Model
	ID        string    `json:"id" db:",ulid"`
	UserID    int64     `json:"-"`
	Label     string    `json:"label"`
	Done      bool      `json:"done" db:",default"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}
