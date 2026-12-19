package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// storeHowToApply keeps how each employer wants applications sent.
func storeHowToApply(ctx context.Context) error {
	return schema.Alter(ctx, "job_postings", func(table *schema.Blueprint) {
		table.JSONB("how_to_apply").Nullable()
	})
}
