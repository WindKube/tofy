package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addRemovalTracking(ctx context.Context) error {
	return schema.Alter(ctx, "requests", func(table *schema.Blueprint) {
		table.Timestamp("removal_queued_at").Nullable()
		table.Boolean("removal_expired").Default(false)
	})
}
