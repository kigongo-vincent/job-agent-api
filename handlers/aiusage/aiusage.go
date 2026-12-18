// Package aiusage shows users how much of their monthly AI allowance is left.
package aiusage

import (
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Usage struct {
	Enabled    bool   `json:"enabled"`
	CapCents   int    `json:"capCents"`
	SpentCents int64  `json:"spentCents"`
	ResetsAt   string `json:"resetsAt"`
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	settings, err := actions.AISettingsOf(r)
	if err != nil {
		return web.Fail(err)
	}
	fresh, err := actions.FreshUser(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	spent, err := actions.AISpentMicros(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(Usage{
		Enabled:    settings.Enabled,
		CapCents:   actions.AICapCents(&fresh, settings),
		SpentCents: (spent + 9_999) / 10_000,
		ResetsAt:   actions.MonthStart(r).AddDate(0, 1, 0).Format("2006-01-02T15:04:05Z07:00"),
	})
}
