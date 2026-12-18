// Package settings controls how the agent behaves: autonomy, pausing, caps, and the blocklist.
package settings

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/forms"
)

type Settings struct {
	Autonomy      forms.Autonomy       `json:"autonomy"`
	Paused        bool                 `json:"paused"`
	PausedUntil   *time.Time           `json:"pausedUntil"`
	WeeklyCap     int                  `json:"weeklyCap"`
	UndoMinutes   int                  `json:"undoMinutes"`
	Blocklist     []string             `json:"blocklist"`
	HideBlocked   bool                 `json:"hideBlocked"`
	Notifications models.Notifications `json:"notifications"`
}

func (f *Settings) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.WeeklyCap, rule.Min(0), rule.Max(1000)),
		rule.Field(&f.UndoMinutes, rule.Min(0), rule.Max(1440)),
		rule.Field(&f.Blocklist, rule.Max(500), rule.Each(rule.Max(255))),
	)
}

// Show returns the settings. A timed pause that has run out ends here.
func Show(r *web.Request) *web.Response {
	workspace, err := actions.WorkspaceOf(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	settings := workspace.SettingsOr()
	if settings.Paused && settings.PausedUntil != nil && settings.PausedUntil.Before(date.Now(r)) {
		settings.Paused, settings.PausedUntil = false, nil
		if err := model.Update(r, workspace, db.Values{"settings": db.NewJSON(settings)}); err != nil {
			return web.Fail(err)
		}
	}

	return web.JSON(settings)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Settings]()
	if err != nil {
		return web.Fail(err)
	}

	workspace, err := actions.WorkspaceOf(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	settings := models.Settings{
		Autonomy:      models.Autonomy(form.Autonomy),
		Paused:        form.Paused,
		PausedUntil:   form.PausedUntil,
		WeeklyCap:     form.WeeklyCap,
		UndoMinutes:   form.UndoMinutes,
		Blocklist:     form.Blocklist,
		HideBlocked:   form.HideBlocked,
		Notifications: form.Notifications,
	}
	if settings.Blocklist == nil {
		settings.Blocklist = []string{}
	}
	if !settings.Paused {
		settings.PausedUntil = nil
	}
	if err := model.Update(r, workspace, db.Values{"settings": db.NewJSON(settings)}); err != nil {
		return web.Fail(err)
	}

	return web.JSON(settings)
}
