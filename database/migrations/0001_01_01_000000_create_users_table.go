package migrations

import (
	"context"

	"go.laravel.com/schema"
	"go.laravel.com/session"
)

func createUsersTable(ctx context.Context) error {
	err := schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("sub").Unique()
		table.String("email")
		table.String("name")
		table.JSON("groups").Default("[]")
		table.Boolean("slack_opt_out").Default(false)
		table.RememberToken()
		table.Timestamp("last_login_at").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return session.CreateTable(ctx)
}
