package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addAdminFieldsToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("role").Default("user")
		table.Timestamp("suspended_at").Nullable()
		table.Timestamp("last_seen_at").Nullable()
	})
}
