package actions

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
)

// KnownSecret is a credential the app reads, listed for admins even before
// it's set.
type KnownSecret struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

const (
	SecretAnthropicKey = "ANTHROPIC_API_KEY"
	SecretAIKey        = "AI_API_KEY"
	SecretPickerKey    = "GOOGLE_PICKER_API_KEY"
)

var KnownSecrets = []KnownSecret{
	{Name: SecretAnthropicKey, Label: "Anthropic API key", Detail: "Used when the AI provider is Anthropic"},
	{Name: SecretAIKey, Label: "AI provider key", Detail: "Used when the AI provider is an OpenAI-compatible link"},
	{Name: SecretPickerKey, Label: "Google Picker key", Detail: "Lets people pick files from Google Drive"},
}

// SecretName is what a custom secret may be called: an environment-style name.
var SecretName = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)

// Secret is the saved value of name, or its environment variable when no admin
// saved one.
func Secret(ctx context.Context, name string) (string, error) {
	saved, err := model.Query[models.AppSecret]().WhereEq("name", name).First(ctx)
	switch {
	case err == nil:
		return saved.Value.Value, nil
	case !db.IsNotFound(err):
		return "", fmt.Errorf("reading secret %s: %w", name, err)
	}

	return services.From(ctx).Env.String(name, ""), nil
}

// SecretState is what admins see of a secret: never its value.
type SecretState struct {
	KnownSecret
	// Source is "app" when saved here, "env" when only the environment sets
	// it, or "" when it isn't set.
	Source    string     `json:"source"`
	Hint      string     `json:"hint"`
	Custom    bool       `json:"custom"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

// SecretStates lists every known secret and every one admins added.
func SecretStates(ctx context.Context) ([]SecretState, error) {
	saved, err := model.Query[models.AppSecret]().OrderBy("name").Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing secrets: %w", err)
	}
	byName := map[string]models.AppSecret{}
	for _, s := range saved {
		byName[s.Name] = s
	}
	state := func(k KnownSecret, custom bool) SecretState {
		st := SecretState{KnownSecret: k, Custom: custom}
		if s, ok := byName[k.Name]; ok {
			st.Source, st.Hint, st.UpdatedAt = "app", hint(s.Value.Value), &s.UpdatedAt
		} else if v := services.From(ctx).Env.String(k.Name, ""); v != "" {
			st.Source, st.Hint = "env", hint(v)
		}
		return st
	}

	var states []SecretState
	for _, k := range KnownSecrets {
		states = append(states, state(k, false))
	}
	for _, s := range saved {
		if !slices.ContainsFunc(KnownSecrets, func(k KnownSecret) bool { return k.Name == s.Name }) {
			states = append(states, state(KnownSecret{Name: s.Name, Label: s.Name}, true))
		}
	}

	return states, nil
}

// SaveSecret stores value under name, encrypted.
func SaveSecret(ctx context.Context, name, value string) error {
	_, _, err := model.UpdateOrCreate[models.AppSecret](ctx, db.Values{"name": name}, db.Values{"value": crypt.NewEncrypted(strings.TrimSpace(value))})
	if err != nil {
		return fmt.Errorf("saving secret %s: %w", name, err)
	}

	return nil
}

// ForgetSecret removes the saved value; the environment variable, if any,
// applies again.
func ForgetSecret(ctx context.Context, name string) error {
	_, err := db.Table("app_secrets").WhereEq("name", name).Delete(ctx)

	return err
}

func hint(v string) string {
	if len(v) <= 8 {
		return "set"
	}

	return "…" + v[len(v)-4:]
}
