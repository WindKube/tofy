package dashboard

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/clock"
	"app/expiry"
	"app/lifecycle"
	"app/models"
)

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	now := clock.Now(r)

	mine, err := model.Query[models.Request]().With("template").WhereEq("requester_id", user.ID).Latest("created_at").OrderByDesc("id").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	visible, err := actions.VisibleRequests(r, actions.Subject(r, user))
	if err != nil {
		return web.Fail(err)
	}
	expiring, err := visible.With("template", "requester").
		WhereIn("state", []lifecycle.State{lifecycle.PROpen, lifecycle.Active}).
		WhereNotNull("expires_at").
		WhereLe("expires_at", now.Add(14*expiry.Day)).
		OrderBy("expires_at").Limit(10).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	inbox, err := model.Query[models.InboxItem]().WhereEq("user_id", user.ID).WhereNull("read_at").Latest("created_at").Limit(10).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Dashboard", inertia.Props{
		"requests": actions.Views(mine, now),
		"expiring": actions.Views(expiring, now),
		"inbox":    inbox,
		"now":      now,
	})
}
