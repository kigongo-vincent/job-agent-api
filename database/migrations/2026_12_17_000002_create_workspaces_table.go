package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWorkspacesTable(ctx context.Context) error {
	return schema.Create(ctx, "workspaces", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.ForeignID("user_id").Unique().Constrained().CascadeOnDelete()
		table.JSONB("resume").Nullable()
		table.JSONB("market").Nullable()
		table.JSONB("search").Nullable()
		table.JSONB("settings").Nullable()
		table.String("onboarding_step").Default("cv")
		table.JSONB("onboarding_done").Default("[]")
		table.Timestamps()
	})
}
