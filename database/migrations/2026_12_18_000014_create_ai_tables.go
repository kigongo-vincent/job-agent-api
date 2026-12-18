package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAITables(ctx context.Context) error {
	err := schema.Create(ctx, "ai_settings", func(table *schema.Blueprint) {
		table.ID()
		table.Boolean("enabled").Default(true)
		table.Integer("default_cap_cents").Default(300)
		table.Integer("budget_cents").Default(0)
		table.JSONB("features")
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "ai_usage", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.ForeignID("user_id").Nullable().Constrained().CascadeOnDelete()
		table.String("feature").Index()
		table.String("model")
		table.BigInteger("input_tokens").Default(0)
		table.BigInteger("output_tokens").Default(0)
		table.BigInteger("cache_read_tokens").Default(0)
		table.BigInteger("cache_write_tokens").Default(0)
		table.BigInteger("cost_micros").Default(0)
		table.Timestamps()
		table.Index("created_at")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Integer("ai_cap_cents").Nullable()
	})
}
