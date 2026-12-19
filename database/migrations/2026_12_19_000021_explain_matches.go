package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// explainMatches stores what each job asks for, and what was compared to reach
// each score, including why a job is out of reach.
func explainMatches(ctx context.Context) error {
	err := schema.Alter(ctx, "job_postings", func(table *schema.Blueprint) {
		table.JSONB("facts").Nullable()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "job_matches", func(table *schema.Blueprint) {
		table.JSONB("checks").Default("[]")
		table.Text("blocker").Nullable()
	})
}
