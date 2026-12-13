package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/connections"
	"app/handlers/dashboard"
	"app/handlers/expiries"
	"app/handlers/inboxreads"
	"app/handlers/removals"
	"app/handlers/requestpreviews"
	"app/handlers/requests"
	"app/handlers/sessions"
	"app/handlers/settings"
	"app/handlers/sociallogin"
	"app/handlers/templateexports"
	"app/handlers/templateimports"
	"app/handlers/templatepreviews"
	"app/handlers/templates"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Get("/auth/{provider}/redirect", sociallogin.Redirect)
		route.Get("/auth/{provider}/callback", sociallogin.Callback)
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Post("/logout", sessions.Destroy).Name("logout")
		route.Get("/", dashboard.Show).Name("dashboard")

		route.Get("/templates", templates.Index).Name("templates.index")
		route.Get("/templates/create", templates.Create).Name("templates.create")
		route.Post("/templates", templates.Store).Name("templates.store")
		route.Post("/templates/preview", templatepreviews.Store).Name("templates.preview")
		route.Post("/templates/import", templateimports.Store).Name("templates.import")
		route.Get("/templates/{template}/edit", templates.Edit).Name("templates.edit")
		route.Put("/templates/{template}", templates.Update).Name("templates.update")
		route.Get("/templates/{template}/export", templateexports.Show).Name("templates.export")

		route.Get("/templates/{template}/requests/create", requests.Create).Name("requests.create")
		route.Post("/templates/{template}/requests/preview", requestpreviews.Store).Name("requests.preview")
		route.Post("/templates/{template}/requests", requests.Store).Name("requests.store")
		route.Get("/requests", requests.Index).Name("requests.index")
		route.Get("/requests/{request}", requests.Show).Name("requests.show")
		route.Post("/requests/{request}/removal", removals.Store).Name("removals.store")
		route.Put("/requests/{request}/expiry", expiries.Update).Name("expiries.update")

		route.Post("/inbox/{item}/read", inboxreads.Store).Name("inbox.read")
		route.Get("/settings", settings.Edit).Name("settings.edit")
		route.Put("/settings", settings.Update).Name("settings.update")

		route.Get("/admin/connections", connections.Index).Name("connections.index")
		route.Post("/admin/connections", connections.Store).Name("connections.store")
		route.Put("/admin/connections/{connection}", connections.Update).Name("connections.update")
		route.Delete("/admin/connections/{connection}", connections.Destroy).Name("connections.destroy")
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
