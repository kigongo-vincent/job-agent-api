package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createJobMatchesTable(ctx context.Context) error {
	return schema.Create(ctx, "job_matches", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignULID("job_posting_id").Constrained().CascadeOnDelete()
		table.Integer("score")
		table.JSONB("matched").Default("[]")
		table.JSONB("missing").Default("[]")
		table.Text("rationale").Default("")
		table.String("state").Default("new")
		table.String("feedback").Nullable()
		table.Timestamps()
		table.Unique("user_id", "job_posting_id")
		table.Index("user_id", "score")
	})
}
