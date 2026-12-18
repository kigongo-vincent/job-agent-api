// Package system shows admins how the server is set up and how its queue is doing.
package system

import (
	"app/actions"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/services"
)

type Status struct {
	Version     string    `json:"version"`
	Environment string    `json:"environment"`
	FrontendURL string    `json:"frontendUrl"`
	Storage     string    `json:"storage"`
	Google      bool      `json:"google"`
	CVParsing   bool      `json:"cvParsing"`
	Queue       Queue     `json:"queue"`
	Database    Database  `json:"database"`
	CheckedAt   time.Time `json:"checkedAt"`
}

type Queue struct {
	Pending int `json:"pending"`
	Failed  int `json:"failed"`
}

type Database struct {
	SizeBytes  int64 `json:"sizeBytes"`
	Migrations int   `json:"migrations"`
}

func Show(r *web.Request) *web.Response {
	cfg := config.From(r)
	s := services.From(r)
	status := Status{
		Version:     laravel.Version,
		Environment: string(cfg.App.Env),
		FrontendURL: s.FrontendURL,
		Storage:     s.StorageDriver,
		Google:      cfg.Social.Google != nil,
		CheckedAt:   date.Now(r),
	}
	_, aiErr := actions.CurrentAIProvider(r)
	status.CVParsing = aiErr == nil

	var err error
	if status.Queue, err = db.SelectOne[Queue](r, "select (select count(*) from jobs) as pending, (select count(*) from failed_jobs) as failed"); err != nil {
		return web.Fail(err)
	}
	if status.Database, err = db.SelectOne[Database](r, "select pg_database_size(current_database()) as size_bytes, (select count(*) from migrations)::int as migrations"); err != nil {
		return web.Fail(err)
	}

	return web.JSON(status)
}
