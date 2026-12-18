package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addDriveFields(ctx context.Context) error {
	err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("drive_folder_id").Nullable()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "documents", func(table *schema.Blueprint) {
		table.String("drive_file_id").Nullable()
		table.Text("drive_link").Nullable()
	})
}
