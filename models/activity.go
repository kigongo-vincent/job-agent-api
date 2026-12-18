package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Agent activity kinds: what the agent was doing for the user.
const (
	ActivityFind   = "find"
	ActivityDraft  = "draft"
	ActivityLetter = "letter"
	ActivitySend   = "send"
	ActivityInbox  = "inbox"
	ActivityCV     = "cv"
)

// Agent activity statuses.
const (
	ActivityRunning = "running"
	ActivityDone    = "done"
	ActivityFailed  = "failed"
)

// AgentActivity is one piece of work the agent did for a user, step by step,
// so the app can show it live.
type AgentActivity struct {
	model.Model
	ID            string                  `json:"id" db:",ulid"`
	UserID        int64                   `json:"-"`
	ApplicationID *string                 `json:"applicationId"`
	Kind          string                  `json:"kind"`
	Status        string                  `json:"status"`
	Title         string                  `json:"title"`
	Steps         db.JSON[[]ActivityStep] `json:"steps"`
	FinishedAt    *time.Time              `json:"finishedAt"`
	CreatedAt     time.Time               `json:"startedAt"`
	UpdatedAt     time.Time               `json:"updatedAt"`
}

// ActivityStep is one line of an activity. The last step of a finished
// activity is its outcome.
type ActivityStep struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}
