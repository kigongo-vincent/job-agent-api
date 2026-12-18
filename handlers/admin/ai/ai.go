// Package ai lets admins control and watch what Claude costs.
package ai

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Feature struct {
	actions.AIFeature
	Enabled     bool  `json:"enabled"`
	Calls       int   `json:"calls"`
	SpentMicros int64 `json:"spentMicros"`
}

type Settings struct {
	Enabled         bool      `json:"enabled"`
	DefaultCapCents int       `json:"defaultCapCents"`
	BudgetCents     int       `json:"budgetCents"`
	Features        []Feature `json:"features"`
}

type Month struct {
	SpentMicros  int64     `json:"spentMicros"`
	Calls        int       `json:"calls"`
	InputTokens  int64     `json:"inputTokens"`
	OutputTokens int64     `json:"outputTokens"`
	Since        time.Time `json:"since"`
}

type Day struct {
	Date        string `json:"date"`
	SpentMicros int64  `json:"spentMicros"`
	Calls       int    `json:"calls"`
}

type User struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Email       string     `json:"email"`
	CapCents    int        `json:"capCents"`
	CustomCap   bool       `json:"customCap"`
	SpentMicros int64      `json:"spentMicros"`
	Calls       int        `json:"calls"`
	LastUsedAt  *time.Time `json:"lastUsedAt"`
}

type Call struct {
	ID           string    `json:"id"`
	UserName     *string   `json:"userName"`
	Feature      string    `json:"feature"`
	Model        string    `json:"model"`
	InputTokens  int64     `json:"inputTokens"`
	OutputTokens int64     `json:"outputTokens"`
	CostMicros   int64     `json:"costMicros"`
	CreatedAt    time.Time `json:"createdAt"`
}

type State struct {
	Settings Settings `json:"settings"`
	Month    Month    `json:"month"`
	Days     []Day    `json:"days"`
	Users    []User   `json:"users"`
	Calls    []Call   `json:"calls"`
}

func Show(r *web.Request) *web.Response {
	settings, err := actions.AISettingsOf(r)
	if err != nil {
		return web.Fail(err)
	}
	since := actions.MonthStart(r)
	state := State{Settings: Settings{Enabled: settings.Enabled, DefaultCapCents: settings.DefaultCapCents, BudgetCents: settings.BudgetCents}}

	state.Month, err = db.SelectOne[Month](r, `select coalesce(sum(cost_micros), 0)::bigint as spent_micros, count(*)::int as calls,
		coalesce(sum(input_tokens), 0)::bigint as input_tokens, coalesce(sum(output_tokens), 0)::bigint as output_tokens
		from ai_usage where created_at >= ?`, since)
	if err != nil {
		return web.Fail(err)
	}
	state.Month.Since = since

	byFeature, err := db.Select[struct {
		Feature     string
		Calls       int
		SpentMicros int64
	}](r, "select feature, count(*)::int as calls, sum(cost_micros)::bigint as spent_micros from ai_usage where created_at >= ? group by feature", since)
	if err != nil {
		return web.Fail(err)
	}
	for _, f := range actions.AIFeatures {
		feature := Feature{AIFeature: f, Enabled: settings.Features.V[f.Key]}
		for _, row := range byFeature {
			if row.Feature == f.Key {
				feature.Calls, feature.SpentMicros = row.Calls, row.SpentMicros
			}
		}
		state.Settings.Features = append(state.Settings.Features, feature)
	}

	if state.Days, err = db.Select[Day](r, `select to_char(d, 'YYYY-MM-DD') as date, coalesce(sum(u.cost_micros), 0)::bigint as spent_micros, count(u.id)::int as calls
		from generate_series(?::date, current_date, interval '1 day') d
		left join ai_usage u on u.created_at::date = d::date
		group by d order by d`, since); err != nil {
		return web.Fail(err)
	}

	users, err := db.Select[struct {
		ID          int64
		Name        string
		Email       string
		AICapCents  *int `db:"ai_cap_cents"`
		SpentMicros int64
		Calls       int
		LastUsedAt  *time.Time
	}](r, `select u.id, u.name, u.email, u.ai_cap_cents,
		coalesce(sum(a.cost_micros) filter (where a.created_at >= ?), 0)::bigint as spent_micros,
		(count(a.id) filter (where a.created_at >= ?))::int as calls,
		max(a.created_at) as last_used_at
		from users u left join ai_usage a on a.user_id = u.id
		where u.role <> ?
		group by u.id order by spent_micros desc, u.name`, since, since, models.RoleAdmin)
	if err != nil {
		return web.Fail(err)
	}
	state.Users = []User{}
	for _, u := range users {
		capCents := settings.DefaultCapCents
		if u.AICapCents != nil {
			capCents = *u.AICapCents
		}
		state.Users = append(state.Users, User{ID: u.ID, Name: u.Name, Email: u.Email, CapCents: capCents, CustomCap: u.AICapCents != nil, SpentMicros: u.SpentMicros, Calls: u.Calls, LastUsedAt: u.LastUsedAt})
	}

	if state.Calls, err = db.Select[Call](r, `select a.id, u.name as user_name, a.feature, a.model, a.input_tokens, a.output_tokens, a.cost_micros, a.created_at
		from ai_usage a left join users u on u.id = a.user_id order by a.created_at desc limit 40`); err != nil {
		return web.Fail(err)
	}

	return web.JSON(state)
}

type Changes struct {
	Enabled         *bool           `json:"enabled"`
	DefaultCapCents *int            `json:"defaultCapCents"`
	BudgetCents     *int            `json:"budgetCents"`
	Features        map[string]bool `json:"features"`
}

func (f *Changes) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.DefaultCapCents, rule.Between(0, 100_000)),
		rule.Field(&f.BudgetCents, rule.Between(0, 10_000_000)),
	)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Changes]()
	if err != nil {
		return web.Fail(err)
	}
	settings, err := actions.AISettingsOf(r)
	if err != nil {
		return web.Fail(err)
	}
	values := db.Values{}
	if form.Enabled != nil {
		values["enabled"] = *form.Enabled
	}
	if form.DefaultCapCents != nil {
		values["default_cap_cents"] = *form.DefaultCapCents
	}
	if form.BudgetCents != nil {
		values["budget_cents"] = *form.BudgetCents
	}
	if form.Features != nil {
		features := map[string]bool{}
		for k, v := range settings.Features.V {
			features[k] = v
		}
		for _, f := range actions.AIFeatures {
			if on, ok := form.Features[f.Key]; ok {
				features[f.Key] = on
			}
		}
		values["features"] = db.NewJSON(features)
	}
	if len(values) > 0 {
		values["updated_at"] = date.Now(r)
		if _, err := db.Table("ai_settings").WhereEq("id", settings.ID).Update(r, values); err != nil {
			return web.Fail(err)
		}
	}

	return Show(r)
}
