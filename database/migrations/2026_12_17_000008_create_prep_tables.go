package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPrepTables(ctx context.Context) error {
	err := schema.Create(ctx, "interviews", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignULID("application_id").Nullable().Constrained().NullOnDelete()
		table.String("title")
		table.String("company")
		table.String("round").Default("")
		table.Timestamp("at")
		table.String("location").Default("")
		table.JSONB("checklist").Default("[]")
		table.JSONB("likely_questions").Default("[]")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "stories", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("title")
		table.String("competency")
		table.Text("situation")
		table.Text("action")
		table.Text("result")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "topics", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("label")
		table.Boolean("done").Default(false)
		table.Timestamps()
	})
}
