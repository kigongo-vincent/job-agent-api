package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// storeWholePostings keeps each advert's own sections beside the posting, so
// lists of jobs never load them, and what's needed to tell whether a board or a
// posting has changed.
func storeWholePostings(ctx context.Context) error {
	err := schema.Alter(ctx, "job_postings", func(table *schema.Blueprint) {
		table.Text("location").Default("").Change()
		table.Text("apply_url").Nullable().Change()
		table.Text("external_id").Nullable().Change()
		table.String("content_hash").Nullable()
		table.Text("fingerprint").Nullable().Index()
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
		table.Text("logo").Nullable().Change()
		table.Text("website").Nullable().Change()
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "job_posting_bodies", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.Foreign("id").References("job_postings").CascadeOnDelete()
		table.JSONB("sections")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "crawler_visits", func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.String("scope")
		table.JSONB("pages")
		table.Timestamps()
	})
}
