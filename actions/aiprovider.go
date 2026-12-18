package actions

import (
	"cmp"
	"context"
	"net/http"

	"app/models"
	"app/services"
	"app/support/ai"
	"app/support/apierror"
	"app/support/cvparse"
)

const (
	ProviderAnthropic = "anthropic"
	ProviderOpenAI    = "openai"
)

var ErrAINotSetUp = apierror.New(http.StatusServiceUnavailable, "ai_not_configured", "No AI provider is set up yet.")

// AIProvider is a configured model: it reads CVs and can prove it works.
type AIProvider interface {
	cvparse.Parser
	Writer
	Ping(ctx context.Context) (ai.Usage, error)
}

// CurrentAIProvider builds the provider admins chose, with its key from the
// secrets. A parser set on the services (as tests do) wins.
func CurrentAIProvider(ctx context.Context) (cvparse.Parser, error) {
	if p := services.From(ctx).CV; p != nil {
		return p, nil
	}
	settings, err := AISettingsOf(ctx)
	if err != nil {
		return nil, err
	}

	return ProviderFor(ctx, settings)
}

// ProviderFor builds the provider settings describe.
func ProviderFor(ctx context.Context, settings models.AISettings) (AIProvider, error) {
	modelName, baseURL := deref(settings.ModelName), deref(settings.BaseURL)
	if settings.Provider == ProviderOpenAI {
		key, err := Secret(ctx, SecretAIKey)
		if err != nil {
			return nil, err
		}
		if baseURL == "" || modelName == "" {
			return nil, ErrAINotSetUp
		}
		return &cvparse.OpenAI{BaseURL: baseURL, APIKey: key, Model: modelName, Price: &ai.Price{
			Input: float64(settings.PriceInputMicros) / 1e6, Output: float64(settings.PriceOutputMicros) / 1e6,
		}}, nil
	}

	key, err := Secret(ctx, SecretAnthropicKey)
	if err != nil {
		return nil, err
	}
	if key == "" {
		return nil, ErrAINotSetUp
	}

	return cvparse.NewClaude(key, cmp.Or(modelName, cvparse.DefaultClaudeModel), baseURL), nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
