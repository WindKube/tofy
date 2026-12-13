package expiries

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/requests"
	"app/models"
)

type change struct {
	TTLDays *int `json:"ttl_days"`
}

func Update(r *web.Request) *web.Response {
	req, resp := requests.Find(r)
	if resp != nil {
		return resp
	}
	in, err := r.Bind[change]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.ChangeExpiry(r, &req, models.CurrentUser(r), in.TTLDays); err != nil {
		return web.InvalidErrors(actions.Invalid(map[string]string{"ttl_days": err.Error()}))
	}
	inertia.Flash(r, "toast", "Expiry updated.")
	return web.RedirectRoute("requests.show", "request", req.ID)
}
