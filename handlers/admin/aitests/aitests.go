// Package aitests lets admins check that the AI provider they set up answers.
package aitests

import (
	"context"
	"time"

	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Result struct {
	OK        bool   `json:"ok"`
	Model     string `json:"model"`
	LatencyMs int64  `json:"latencyMs"`
	Error     string `json:"error,omitempty"`
}

const featureTest = "connection_test"

func Store(r *web.Request) *web.Response {
	settings, err := actions.AISettingsOf(r)
	if err != nil {
		return web.Fail(err)
	}
	provider, err := actions.ProviderFor(r, settings)
	if err != nil {
		return web.Fail(err)
	}

	ctx, cancel := context.WithTimeout(r, 45*time.Second)
	defer cancel()
	started := time.Now()
	usage, err := provider.Ping(ctx)
	result := Result{OK: err == nil, Model: usage.Model, LatencyMs: time.Since(started).Milliseconds()}
	if err != nil {
		result.Error = err.Error()
	}
	if recordErr := actions.RecordAI(r, models.CurrentUser(r), featureTest, usage); recordErr != nil {
		return web.Fail(recordErr)
	}

	return web.JSON(result)
}
