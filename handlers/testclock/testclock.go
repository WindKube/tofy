// Package testclock moves Tofy's clock in end-to-end tests. It only answers when
// TOFY_TEST_CLOCK=true; never enable that in production.
package testclock

import (
	"net/http"
	"time"

	"go.laravel.com/web"

	"app/actions"
	"app/clock"
	"app/services"
)

type input struct {
	OffsetSeconds int64 `json:"offset_seconds"`
	Sweep         bool  `json:"sweep"`
}

func Store(r *web.Request) *web.Response {
	if !services.From(r).TestClock {
		return web.Abort(http.StatusNotFound)
	}
	in, err := r.Bind[input]()
	if err != nil {
		return web.Fail(err)
	}
	if err := clock.SetOffset(r, time.Duration(in.OffsetSeconds)*time.Second); err != nil {
		return web.Fail(err)
	}
	if in.Sweep {
		if err := actions.SweepExpiry(r); err != nil {
			return web.Fail(err)
		}
	}
	return web.JSON(map[string]any{"now": clock.Now(r)})
}
