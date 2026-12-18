package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// AISettings is the single row admins use to control Claude spending.
type AISettings struct {
	model.Model
	ID int64 `json:"-"`
	// Enabled is the master switch for every AI feature.
	Enabled bool `json:"enabled" db:",default"`
	// DefaultCapCents is each user's monthly allowance unless an admin sets
	// their own cap.
	DefaultCapCents int `json:"defaultCapCents" db:",default"`
	// BudgetCents caps what all users together spend in a month; 0 means no
	// overall limit.
	BudgetCents int                      `json:"budgetCents" db:",default"`
	Features    db.JSON[map[string]bool] `json:"-"`
	CreatedAt   time.Time                `json:"-"`
	UpdatedAt   time.Time                `json:"updatedAt"`
}

// AIUsage is one Claude call: who it was for, what it did and what it cost.
type AIUsage struct {
	model.Model
	ID               string    `json:"id" db:",ulid"`
	UserID           *int64    `json:"-"`
	Feature          string    `json:"feature"`
	ModelName        string    `json:"model" db:"model"`
	InputTokens      int64     `json:"inputTokens"`
	OutputTokens     int64     `json:"outputTokens"`
	CacheReadTokens  int64     `json:"cacheReadTokens"`
	CacheWriteTokens int64     `json:"cacheWriteTokens"`
	CostMicros       int64     `json:"costMicros"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"-"`
}

func (AIUsage) TableName() string { return "ai_usage" }

func (AISettings) TableName() string { return "ai_settings" }
