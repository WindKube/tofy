package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/actions"
	"app/services"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	sweep := s.Call("tofy-expiry", actions.SweepExpiry)
	if services.From(ctx).TestClock {
		sweep.EveryFiveSeconds()
	} else {
		sweep.EveryMinute()
	}
	s.Call("tofy-reconcile", actions.ReconcileAll).EveryFiveMinutes()
}
