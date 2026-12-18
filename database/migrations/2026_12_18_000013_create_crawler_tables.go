package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCrawlerTables(ctx context.Context) error {
	err := schema.Create(ctx, "crawler_settings", func(table *schema.Blueprint) {
		table.ID()
		table.Boolean("paused").Default(false)
		table.JSONB("extra_titles")
		table.JSONB("sources")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "crawler_runs", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.String("source").Index()
		table.String("trigger")
		table.String("status").Index()
		table.Integer("found").Default(0)
		table.Integer("imported").Default(0)
		table.Text("error").Nullable()
		table.JSONB("log")
		table.Timestamp("started_at").Nullable()
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()
	})
}
