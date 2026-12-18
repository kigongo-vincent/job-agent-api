package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAgentActivitiesTable(ctx context.Context) error {
	return schema.Create(ctx, "agent_activities", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.BigInteger("user_id").Index()
		table.String("application_id").Nullable()
		table.String("kind")
		table.String("status")
		table.String("title")
		table.JSONB("steps")
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()
		table.Index("user_id", "updated_at")
	})
}
