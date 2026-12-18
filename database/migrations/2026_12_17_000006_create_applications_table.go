package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createApplicationsTable(ctx context.Context) error {
	return schema.Create(ctx, "applications", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignULID("job_posting_id").Nullable().Constrained().NullOnDelete()
		table.String("title")
		table.String("company")
		table.String("company_logo").Nullable()
		table.String("stage").Index()
		table.String("detail").Nullable()
		table.String("channel")
		table.Integer("missing").Default(0)
		table.String("needs").Nullable()
		table.JSONB("draft").Nullable()
		table.String("updated_by").Default("system")
		table.Timestamp("submitted_at").Nullable()
		table.Timestamp("responded_at").Nullable()
		table.Timestamp("interviewed_at").Nullable()
		table.Timestamp("offered_at").Nullable()
		table.Timestamps()
	})
}
