package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/testclock"
	"app/handlers/webhooks"
)

// Bare routes get no session or CSRF check: git hosts call them.
func Bare(route *routing.Router, cfg *config.Config) {
	route.Post("/webhooks/{connection}", webhooks.Store)
	route.Post("/testing/clock", testclock.Store)
}
