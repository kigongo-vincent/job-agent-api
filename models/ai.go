package models

import (
	"time"

	"go.laravel.com/crypt"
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
	// Provider is anthropic, or openai for any OpenAI-compatible API (Groq,
	// OpenRouter, Together, Ollama...).
	Provider string  `json:"provider" db:",default"`
	BaseURL  *string `json:"baseUrl"`
	// ModelName overrides the provider's default model.
	ModelName *string `json:"model" db:"model"`
	// The price of an openai provider, in micro-dollars per million tokens;
	// Anthropic models are priced from a table.
	PriceInputMicros  int64     `json:"priceInputMicros" db:",default"`
	PriceOutputMicros int64     `json:"priceOutputMicros" db:",default"`
	CreatedAt         time.Time `json:"-"`
	UpdatedAt         time.Time `json:"updatedAt"`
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

// AppSecret is a credential an admin saved in the app. It overrides the
// environment variable of the same name.
type AppSecret struct {
	model.Model
	ID        int64                   `json:"-"`
	Name      string                  `json:"name"`
	Value     crypt.Encrypted[string] `json:"-"`
	CreatedAt time.Time               `json:"-"`
	UpdatedAt time.Time               `json:"updatedAt"`
}
