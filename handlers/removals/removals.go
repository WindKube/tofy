package removals

import (
	"go.laravel.com/inertia"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/requests"
	"app/lifecycle"
	"app/models"
)

// Store is "Remove now": it cancels an unmerged request or opens its removal PR.
func Store(r *web.Request) *web.Response {
	req, resp := requests.Find(r)
	if resp != nil {
		return resp
	}
	if req.State.Terminal() || req.State == lifecycle.RemovalPROpen {
		return web.Back()
	}
	user := models.CurrentUser(r)
	if err := actions.Record(r, &req, user, models.NoteEvent, "Removal requested."); err != nil {
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, actions.Remove{RequestID: req.ID, ActorID: &user.ID, Reason: "Removal requested by " + user.Email + "."}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Removal queued.")
	return web.RedirectRoute("requests.show", "request", req.ID)
}
