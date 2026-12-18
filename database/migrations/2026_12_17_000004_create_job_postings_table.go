package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createJobPostingsTable(ctx context.Context) error {
	return schema.Create(ctx, "job_postings", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.ForeignULID("company_id").Constrained().CascadeOnDelete()
		table.String("title")
		table.String("location").Default("")
		table.String("work_mode")
		table.String("salary").Nullable()
		table.String("source")
		table.String("channel")
		table.String("apply_email").Nullable()
		table.String("apply_url").Nullable()
		table.Timestamp("posted_at").Index()
		table.Timestamp("deadline").Nullable()
		table.Text("summary").Default("")
		table.JSONB("responsibilities").Default("[]")
		table.JSONB("requirements").Default("[]")
		table.JSONB("benefits").Default("[]")
		table.JSONB("skills").Default("[]")
		table.JSONB("flags").Default("[]")
		table.JSONB("questions").Default("[]")
		table.JSONB("documents").Default("[]")
		table.Timestamps()
	})
}
