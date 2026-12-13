package actions

import (
	"context"
	"fmt"
	"log/slog"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/clock"
	"app/lifecycle"
	"app/models"
)

func actorID(actor *models.User) *int64 {
	if actor == nil {
		return nil
	}
	return &actor.ID
}

func Record(ctx context.Context, req *models.Request, actor *models.User, kind models.EventKind, message string) error {
	ev := models.RequestEvent{RequestID: req.ID, ActorID: actorID(actor), Kind: kind, Message: message}
	return model.Create(ctx, &ev)
}

// Move changes a request's state, writes the audit entry and queues notifications.
func Move(ctx context.Context, req *models.Request, to lifecycle.State, actor *models.User, message string, extra db.Values) error {
	from := req.State
	if err := lifecycle.Transition(from, to); err != nil {
		return err
	}
	values := db.Values{"state": to}
	for k, v := range extra {
		values[k] = v
	}
	if to.Terminal() {
		values["finished_at"] = clock.Now(ctx)
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, req, values); err != nil {
			return err
		}
		f, t := string(from), string(to)
		ev := models.RequestEvent{RequestID: req.ID, ActorID: actorID(actor), Kind: models.StateChange, FromState: &f, ToState: &t, Message: message}
		return model.Create(ctx, &ev)
	})
	if err != nil {
		return fmt.Errorf("moving request %d to %s: %w", req.ID, to, err)
	}
	slog.InfoContext(ctx, "request state changed", "request", req.ID, "from", from, "to", to)
	return nil
}

func fail(ctx context.Context, req *models.Request, err error) error {
	msg := err.Error()
	_ = model.Update(ctx, req, db.Values{"error": msg})
	_ = Record(ctx, req, nil, models.ErrorEvent, msg)
	return err
}
