package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// storeCommonAnswers keeps what the user answers once for every form.
func storeCommonAnswers(ctx context.Context) error {
	return schema.Alter(ctx, "workspaces", func(table *schema.Blueprint) {
		table.JSONB("common_answers").Nullable()
	})
}
