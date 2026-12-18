package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAccountTokensTable(ctx context.Context) error {
	return schema.Create(ctx, "account_tokens", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.String("email").Index()
		table.String("kind")
		table.String("token_hash").Unique()
		table.Timestamp("expires_at")
		table.Timestamp("used_at").Nullable()
		table.Timestamps()
	})
}
