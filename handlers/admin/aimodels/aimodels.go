// Package aimodels lists the models a provider link offers, so admins pick one
// instead of typing its name.
package aimodels

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"go.laravel.com/httpclient"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type Lookup struct {
	Provider string `json:"provider"`
	BaseURL  string `json:"baseUrl"`
	// APIKey is the key being typed; empty uses the saved one.
	APIKey string `json:"apiKey"`
}

func (f *Lookup) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Provider, rule.Required, rule.In(actions.ProviderAnthropic, actions.ProviderOpenAI)),
		rule.Field(&f.BaseURL, rule.Max(500)),
		rule.Field(&f.APIKey, rule.Max(500)),
	)
}

type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type List struct {
	Models []Model `json:"models"`
	Error  string  `json:"error,omitempty"`
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Lookup]()
	if err != nil {
		return web.Fail(err)
	}
	key := strings.TrimSpace(form.APIKey)
	if key == "" {
		saved := actions.SecretAnthropicKey
		if form.Provider == actions.ProviderOpenAI {
			saved = actions.SecretAIKey
		}
		if key, err = actions.Secret(r, saved); err != nil {
			return web.Fail(err)
		}
	}

	ctx, cancel := context.WithTimeout(r, 20*time.Second)
	defer cancel()
	var models []Model
	if form.Provider == actions.ProviderOpenAI {
		models, err = openAIModels(ctx, strings.TrimSpace(form.BaseURL), key)
	} else {
		models, err = anthropicModels(ctx, strings.TrimSpace(form.BaseURL), key)
	}
	if err != nil {
		return web.JSON(List{Models: []Model{}, Error: err.Error()})
	}

	return web.JSON(List{Models: models})
}

func anthropicModels(ctx context.Context, baseURL, key string) ([]Model, error) {
	if key == "" {
		return nil, fmt.Errorf("add an API key to see the models")
	}
	opts := []option.RequestOption{option.WithAPIKey(key)}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	client := anthropic.NewClient(opts...)
	models := []Model{}
	pager := client.Models.ListAutoPaging(ctx, anthropic.ModelListParams{Limit: anthropic.Int(100)})
	for pager.Next() {
		m := pager.Current()
		models = append(models, Model{ID: m.ID, Name: cmp.Or(m.DisplayName, m.ID)})
	}

	return models, pager.Err()
}

func openAIModels(ctx context.Context, baseURL, key string) ([]Model, error) {
	if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
		return nil, fmt.Errorf("add the link first")
	}
	req := httpclient.AcceptJSON().Timeout(20 * time.Second)
	if key != "" {
		req = req.Token(key)
	}
	res, err := req.Get(ctx, strings.TrimRight(baseURL, "/")+"/models")
	if err != nil {
		return nil, err
	}
	if res.Failed() {
		return nil, fmt.Errorf("the link answered with status %d", res.Status)
	}
	out, err := res.JSON[struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}]()
	if err != nil {
		return nil, fmt.Errorf("the link didn't return a model list")
	}
	models := []Model{}
	for _, m := range out.Data {
		if m.ID != "" {
			models = append(models, Model{ID: m.ID, Name: cmp.Or(m.Name, m.ID)})
		}
	}
	slices.SortFunc(models, func(a, b Model) int { return strings.Compare(a.ID, b.ID) })

	return models, nil
}
