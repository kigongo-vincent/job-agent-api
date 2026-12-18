package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCompaniesTable(ctx context.Context) error {
	return schema.Create(ctx, "companies", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.String("name").Unique()
		table.String("logo").Nullable()
		table.String("tagline").Default("")
		table.Text("about").Default("")
		table.String("industry").Default("")
		table.String("size").Default("")
		table.Integer("founded").Nullable()
		table.String("headquarters").Default("")
		table.String("website").Nullable()
		table.Boolean("verified").Default(false)
		table.Timestamps()
	})
}
