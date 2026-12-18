package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addGmailFieldsToApplicationsTable(ctx context.Context) error {
	return schema.Alter(ctx, "applications", func(table *schema.Blueprint) {
		table.String("sent_to").Nullable()
		table.String("gmail_message_id").Nullable()
		table.String("gmail_thread_id").Nullable()
		table.Timestamp("synced_at").Nullable()
	})
}
