package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTofyTables(ctx context.Context) error {
	steps := []func(ctx context.Context) error{
		func(ctx context.Context) error {
			return schema.Create(ctx, "git_connections", func(table *schema.Blueprint) {
				table.ID()
				table.String("name").Unique()
				table.String("provider")
				table.String("base_url")
				table.String("api_url").Nullable()
				table.BigInteger("app_id").Nullable()
				table.Text("credentials")
				table.Text("webhook_secret")
				table.Timestamps()
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "templates", func(table *schema.Blueprint) {
				table.ID()
				table.String("slug").Unique()
				table.String("name")
				table.String("owner_group")
				table.JSON("allowed_groups").Default("[]")
				table.Integer("current_version").Default(0)
				table.Boolean("locked").Default(false)
				table.Boolean("archived").Default(false)
				table.Timestamps()
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "template_versions", func(table *schema.Blueprint) {
				table.ID()
				table.ForeignID("template_id").Constrained().CascadeOnDelete()
				table.Integer("version")
				table.String("name")
				table.String("owner_group")
				table.JSON("spec")
				table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
				table.Timestamps()
				table.Unique("template_id", "version")
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "requests", func(table *schema.Blueprint) {
				table.ID()
				table.ForeignID("template_id").Constrained()
				table.ForeignID("template_version_id").Constrained()
				table.ForeignID("requester_id").References("users")
				table.String("title")
				table.String("state")
				table.JSON("vars")
				table.String("base_path")
				table.JSON("files")
				table.String("repo")
				table.String("base_branch")
				table.ForeignID("connection_id").References("git_connections")
				table.String("branch").Nullable()
				table.Integer("pr_number").Nullable()
				table.String("pr_url").Nullable()
				table.String("removal_branch").Nullable()
				table.Integer("removal_pr_number").Nullable()
				table.String("removal_pr_url").Nullable()
				table.Timestamp("removal_opened_at").Nullable()
				table.Boolean("modified").Default(false)
				table.Boolean("deleted_externally").Default(false)
				table.Boolean("removed_externally").Default(false)
				table.JSON("drift").Nullable()
				table.Timestamp("expires_at").Nullable()
				table.Timestamp("reminded_7d_at").Nullable()
				table.Timestamp("reminded_1d_at").Nullable()
				table.Timestamp("merged_at").Nullable()
				table.Timestamp("finished_at").Nullable()
				table.Timestamp("checked_at").Nullable()
				table.Text("error").Nullable()
				table.Timestamps()
				table.Index("state")
				table.Index("repo", "pr_number")
				table.Index("repo", "removal_pr_number")
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "request_events", func(table *schema.Blueprint) {
				table.ID()
				table.ForeignID("request_id").Constrained().CascadeOnDelete()
				table.ForeignID("actor_id").Nullable().References("users").NullOnDelete()
				table.String("kind")
				table.String("from_state").Nullable()
				table.String("to_state").Nullable()
				table.Text("message")
				table.Timestamps()
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "inbox_items", func(table *schema.Blueprint) {
				table.ID()
				table.ForeignID("user_id").Constrained().CascadeOnDelete()
				table.ForeignID("request_id").Constrained().CascadeOnDelete()
				table.String("kind")
				table.Text("message")
				table.Timestamp("read_at").Nullable()
				table.Timestamps()
			})
		},
		func(ctx context.Context) error {
			return schema.Create(ctx, "app_settings", func(table *schema.Blueprint) {
				table.ID()
				table.String("key").Unique()
				table.Text("value")
				table.Timestamps()
			})
		},
	}
	for _, step := range steps {
		if err := step(ctx); err != nil {
			return err
		}
	}
	return nil
}
