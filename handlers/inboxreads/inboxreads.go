package inboxreads

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/clock"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	item, err := model.FromRoute[models.InboxItem](r, "item")
	if err != nil {
		return web.Fail(err)
	}
	if item.UserID != models.CurrentUser(r).ID {
		return web.Abort(http.StatusNotFound)
	}
	if err := model.Update(r, &item, db.Values{"read_at": clock.Now(r)}); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
