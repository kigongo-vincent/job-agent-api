package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addGoogleOffToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.JSONB("google_off").Default("[]")
	})
}
