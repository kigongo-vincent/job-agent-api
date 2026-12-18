package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addExternalIDToJobPostingsTable(ctx context.Context) error {
	return schema.Alter(ctx, "job_postings", func(table *schema.Blueprint) {
		table.String("external_id").Nullable()
		table.Unique("source", "external_id")
	})
}
