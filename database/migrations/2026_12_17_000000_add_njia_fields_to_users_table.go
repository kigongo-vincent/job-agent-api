package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addNjiaFieldsToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("password").Nullable().Change()
		table.String("avatar_url").Nullable()
		table.String("provider").Nullable()
		table.String("provider_id").Nullable()
		table.Text("google_token").Nullable()
		table.JSONB("google_grants").Default("{}")
		table.Timestamp("onboarded_at").Nullable()
		table.Unique("provider", "provider_id")
	})
}
