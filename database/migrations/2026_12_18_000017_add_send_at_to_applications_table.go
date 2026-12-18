package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addSendAtToApplicationsTable(ctx context.Context) error {
	return schema.Alter(ctx, "applications", func(table *schema.Blueprint) {
		table.Timestamp("send_at").Nullable()
	})
}
