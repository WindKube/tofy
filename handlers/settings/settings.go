package settings

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

func Edit(r *web.Request) *web.Response {
	return inertia.Render("Settings", inertia.Props{"slackEnabled": services.From(r).Notifier.Enabled()})
}

type preferences struct {
	SlackOptOut bool `json:"slack_opt_out"`
}

func Update(r *web.Request) *web.Response {
	in, err := r.Bind[preferences]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if err := model.Update(r, user, db.Values{"slack_opt_out": in.SlackOptOut}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Settings saved.")
	return web.RedirectRoute("settings.edit")
}
