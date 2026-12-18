package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createFeedbackTable(ctx context.Context) error {
	return schema.Create(ctx, "feedback", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("kind")
		table.Text("message")
		table.String("page").Nullable()
		table.Timestamps()
	})
}
