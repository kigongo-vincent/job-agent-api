package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createDocumentsTable(ctx context.Context) error {
	return schema.Create(ctx, "documents", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("kind")
		table.String("label")
		table.String("file_name")
		table.String("mime")
		table.BigInteger("size_bytes")
		table.String("path")
		table.Boolean("auto_attach").Default(true)
		table.Boolean("hidden").Default(false)
		table.Timestamps()
		table.SoftDeletes()
	})
}
