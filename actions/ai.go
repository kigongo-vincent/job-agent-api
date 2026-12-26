package actions

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/ai"
	"app/support/apierror"
)

// AIFeature is something in the app that calls Claude. Admins switch each one
// on or off.
type AIFeature struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

const (
	AICVReading   = "cv_reading"
	AIFormFilling = "form_filling"
	AIWriting     = "writing_help"
)

var AIFeatures = []AIFeature{
	{Key: AICVReading, Label: "CV reading", Detail: "Fills in the profile from an uploaded CV"},
	{Key: AICoverLetter, Label: "Cover letters", Detail: "Writes the cover letter and email for a job from the profile"},
	{Key: AIFormFilling, Label: "Web form answers", Detail: "Answers employers' form questions from the profile, looking the employer up on the web when a question is about them"},
	{Key: AIWriting, Label: "Profile writing", Detail: "Improves the summary and work history when someone asks"},
	{Key: AIJobSearch, Label: "Web job search", Detail: "Searches the web for jobs that fit each person's search, adding to what the crawler finds"},
}

var (
	ErrAIOff           = apierror.New(http.StatusForbidden, "ai_off", "AI features are switched off right now.")
	ErrAIFeatureOff    = apierror.New(http.StatusForbidden, "ai_feature_off", "This AI feature is switched off right now.")
	ErrAICapReached    = apierror.New(http.StatusTooManyRequests, "ai_cap_reached", "You've used this month's AI allowance. It resets on the 1st.")
	ErrAIBudgetReached = apierror.New(http.StatusTooManyRequests, "ai_budget_reached", "Njia has used this month's AI budget. It resets on the 1st.")
)

// AISettingsOf returns the AI settings, with every feature filled in.
func AISettingsOf(ctx context.Context) (models.AISettings, error) {
	settings, _, err := model.FirstOrCreate[models.AISettings](ctx, db.Values{"id": 1}, db.Values{"features": db.NewJSON(map[string]bool{})})
	if err != nil {
		return settings, fmt.Errorf("loading ai settings: %w", err)
	}
	if settings.Features.V == nil {
		settings.Features.V = map[string]bool{}
	}
	for _, f := range AIFeatures {
		if _, ok := settings.Features.V[f.Key]; !ok {
			settings.Features.V[f.Key] = true
		}
	}

	return settings, nil
}

// AICapCents is a user's monthly allowance: their own cap, or the default.
func AICapCents(user *models.User, settings models.AISettings) int {
	if user.AICapCents != nil {
		return *user.AICapCents
	}

	return settings.DefaultCapCents
}

// MonthStart is midnight UTC on the first of the current month, when
// allowances reset.
func MonthStart(ctx context.Context) time.Time {
	now := date.Now(ctx).UTC()

	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// AISpentMicros is what a user (or everyone, with userID 0) spent this month.
func AISpentMicros(ctx context.Context, userID int64) (int64, error) {
	total, err := db.SelectOne[struct{ Total int64 }](ctx, "select coalesce(sum(cost_micros), 0)::bigint as total from ai_usage where created_at >= ? and (? = 0 or user_id = ?)", MonthStart(ctx), userID, userID)

	return total.Total, err
}

// AllowAI reports whether user may make a call for feature now.
func AllowAI(ctx context.Context, user *models.User, feature string) error {
	settings, err := AISettingsOf(ctx)
	if err != nil {
		return err
	}
	switch {
	case !settings.Enabled:
		return ErrAIOff
	case !settings.Features.V[feature]:
		return ErrAIFeatureOff
	}

	// Read the cap fresh: an admin may have changed it since the user signed in.
	fresh, err := FreshUser(ctx, user.ID)
	if err != nil {
		return err
	}
	capCents := AICapCents(&fresh, settings)
	if capCents <= 0 {
		return ErrAICapReached
	}
	spent, err := AISpentMicros(ctx, user.ID)
	if err != nil {
		return err
	}
	if spent >= int64(capCents)*10_000 {
		return ErrAICapReached
	}
	if settings.BudgetCents > 0 {
		all, err := AISpentMicros(ctx, 0)
		if err != nil {
			return err
		}
		if all >= int64(settings.BudgetCents)*10_000 {
			return ErrAIBudgetReached
		}
	}

	return nil
}

// RecordAI saves what one call used. A call that failed still used tokens, so
// callers record it either way.
func RecordAI(ctx context.Context, user *models.User, feature string, usage ai.Usage) error {
	if usage.Input == 0 && usage.Output == 0 {
		return nil
	}
	row := models.AIUsage{
		UserID:           &user.ID,
		Feature:          feature,
		ModelName:        usage.Model,
		InputTokens:      usage.Input,
		OutputTokens:     usage.Output,
		CacheReadTokens:  usage.CacheRead,
		CacheWriteTokens: usage.CacheWrite,
		CostMicros:       ai.CostMicros(usage),
	}

	return model.Create(ctx, &row)
}

// FreshUser reloads a user, for settings an admin may have changed mid-session.
func FreshUser(ctx context.Context, id int64) (models.User, error) {
	return model.Find[models.User](ctx, id)
}
