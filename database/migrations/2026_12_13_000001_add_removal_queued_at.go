package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addRemovalQueuedAt(ctx context.Context) error {
	return schema.Alter(ctx, "requests", func(table *schema.Blueprint) {
		table.Timestamp("removal_queued_at").Nullable()
	})
}
