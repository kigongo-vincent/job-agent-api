package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addAIProviderAndSecrets(ctx context.Context) error {
	err := schema.Alter(ctx, "ai_settings", func(table *schema.Blueprint) {
		table.String("provider").Default("anthropic")
		table.Text("base_url").Nullable()
		table.Text("model").Nullable()
		table.BigInteger("price_input_micros").Default(0)
		table.BigInteger("price_output_micros").Default(0)
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "app_secrets", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.Text("value")
		table.Timestamps()
	})
}
