package bootstrap

import (
	"context"
	"log/slog"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/oidc"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Register: registerOIDC,
		Routes: laravel.Routes{
			Web:    routes.Web,
			Bare:   routes.Bare,
			Health: "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver, sqlite.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

func registerOIDC(app *laravel.Registrar) error {
	settings := services.AuthFrom(app.Env())
	if settings.Issuer == "" || settings.ClientID == "" {
		slog.Warn("OIDC_ISSUER or OIDC_CLIENT_ID is not set: sign-in is disabled")
		return nil
	}
	timeout := time.Duration(app.Env().Int("OIDC_DISCOVERY_TIMEOUT", 30)) * time.Second
	ep, err := oidc.Discover(context.Background(), settings.Issuer, timeout)
	if err != nil {
		slog.Error("OIDC discovery failed: sign-in is disabled", "issuer", settings.Issuer, "error", err)
		return nil
	}
	app.SocialProvider(oidc.Provider, oidc.OAuth2(ep, settings.ClientID, settings.ClientSecret, settings.Scopes))
	return nil
}

func share(r *web.Request) (inertia.Props, error) {
	props := inertia.Props{
		"name":         config.From(r).App.Name,
		"status":       r.Session().Get("status"),
		"providerName": services.From(r).Auth.ProviderName,
		"auth":         nil,
	}
	if user := models.CurrentUser(r); user != nil {
		s := actions.Subject(r, user)
		props["auth"] = map[string]any{
			"user":  user,
			"admin": s.Admin,
		}
	}
	return props, nil
}
