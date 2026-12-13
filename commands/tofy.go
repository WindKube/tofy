package commands

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
)

// ImportTemplates loads template YAML files, for templates managed as code.
type ImportTemplates struct{}

func (*ImportTemplates) Name() string { return "tofy:import" }
func (*ImportTemplates) Description() string {
	return "Import template YAML files (creates a new version when they changed)"
}
func (*ImportTemplates) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "FILE", Description: "Template YAML files", Required: true, Many: true}}
}

func (*ImportTemplates) Run(ctx context.Context, c *console.Console) error {
	for _, path := range c.Args {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		tmpl, errs, err := actions.ImportYAML(ctx, data, nil)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if len(errs) > 0 {
			return fmt.Errorf("%s: %v", path, errs)
		}
		c.Successf("%s: %s is at version %d", path, tmpl.Slug, tmpl.CurrentVersion)
	}
	return nil
}

// UpsertConnection creates or updates a git connection from flags and environment
// variables, so deployments can configure Tofy without the UI.
type UpsertConnection struct {
	name, provider, baseURL, apiURL     string
	appID                               int64
	tokenEnv, keyFile, webhookSecretEnv string
}

func (*UpsertConnection) Name() string        { return "tofy:connection" }
func (*UpsertConnection) Description() string { return "Create or update a git connection" }

func (u *UpsertConnection) Flags(flags *flag.FlagSet) {
	flags.StringVar(&u.name, "name", "", "Connection name")
	flags.StringVar(&u.provider, "provider", "forgejo", "forgejo, github_app or github_token")
	flags.StringVar(&u.baseURL, "base-url", "", "Web URL of the git host")
	flags.StringVar(&u.apiURL, "api-url", "", "API URL (GitHub Enterprise only)")
	flags.Int64Var(&u.appID, "app-id", 0, "GitHub App ID")
	flags.StringVar(&u.tokenEnv, "token-env", "", "Environment variable holding the token")
	flags.StringVar(&u.keyFile, "private-key-file", "", "GitHub App private key (PEM) file")
	flags.StringVar(&u.webhookSecretEnv, "webhook-secret-env", "", "Environment variable holding the webhook secret")
}

func (u *UpsertConnection) Run(ctx context.Context, c *console.Console) error {
	if u.name == "" || u.baseURL == "" {
		return fmt.Errorf("--name and --base-url are required")
	}
	creds := models.Credentials{}
	if u.tokenEnv != "" {
		creds.Token = os.Getenv(u.tokenEnv)
	}
	if u.keyFile != "" {
		key, err := os.ReadFile(u.keyFile)
		if err != nil {
			return err
		}
		creds.PrivateKey = string(key)
	}
	values := db.Values{
		"provider":       models.Provider(u.provider),
		"base_url":       strings.TrimRight(u.baseURL, "/"),
		"credentials":    crypt.NewEncrypted(creds),
		"webhook_secret": crypt.NewEncrypted(os.Getenv(u.webhookSecretEnv)),
	}
	if u.apiURL != "" {
		values["api_url"] = u.apiURL
	}
	if u.appID != 0 {
		values["app_id"] = u.appID
	}
	conn, _, err := model.FirstOrCreate[models.GitConnection](ctx, db.Values{"name": u.name}, values)
	if err != nil {
		return err
	}
	if err := model.Update(ctx, &conn, values); err != nil {
		return err
	}
	c.Successf("Connection %s (id %d) saved. Webhook URL: %s/webhooks/%d", conn.Name, conn.ID, strings.TrimSuffix(config.From(ctx).App.URL, "/"), conn.ID)
	return nil
}

type Sweep struct{}

func (*Sweep) Name() string        { return "tofy:sweep" }
func (*Sweep) Description() string { return "Handle expired requests and send due reminders now" }
func (*Sweep) Run(ctx context.Context, c *console.Console) error {
	return actions.SweepExpiry(ctx)
}

type ReconcileNow struct{}

func (*ReconcileNow) Name() string        { return "tofy:reconcile" }
func (*ReconcileNow) Description() string { return "Queue a reconcile of every open or active request" }
func (*ReconcileNow) Run(ctx context.Context, c *console.Console) error {
	return actions.ReconcileAll(ctx)
}
