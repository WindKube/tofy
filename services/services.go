package services

import (
	"context"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/connections"
	"app/notify"
)

type Services struct {
	Auth      Auth
	Git       *connections.Registry
	Notifier  notify.Notifier
	TestClock bool
}

// Auth holds the OIDC settings. Discovery happens in bootstrap, where the provider is registered.
type Auth struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	Scopes       []string
	GroupsClaim  string
	AdminGroup   string
	ProviderName string
}

func New(env *config.Env, app *laravel.App) Services {
	var notifier notify.Notifier = notify.Disabled{}
	if token := env.String("SLACK_BOT_TOKEN", ""); token != "" {
		notifier = notify.NewSlack(token, env.String("SLACK_API_URL", ""))
	}
	return Services{
		Auth:      AuthFrom(env),
		Git:       connections.NewRegistry(),
		Notifier:  notifier,
		TestClock: env.Bool("TOFY_TEST_CLOCK", false),
	}
}

func AuthFrom(env *config.Env) Auth {
	return Auth{
		Issuer:       strings.TrimRight(env.String("OIDC_ISSUER", ""), "/"),
		ClientID:     env.String("OIDC_CLIENT_ID", ""),
		ClientSecret: env.String("OIDC_CLIENT_SECRET", ""),
		Scopes:       strings.Fields(strings.ReplaceAll(env.String("OIDC_SCOPES", "openid profile email groups"), ",", " ")),
		GroupsClaim:  env.String("OIDC_GROUPS_CLAIM", "groups"),
		AdminGroup:   env.String("TOFY_ADMIN_GROUP", ""),
		ProviderName: env.String("OIDC_PROVIDER_NAME", "SSO"),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
