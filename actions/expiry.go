package actions

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/clock"
	"app/expiry"
	"app/lifecycle"
	"app/models"
)

// SweepExpiry queues removal of expired requests and sends due reminders.
func SweepExpiry(ctx context.Context) error {
	now := clock.Now(ctx)
	live := []lifecycle.State{lifecycle.Pending, lifecycle.PROpen, lifecycle.Active, lifecycle.Failed}
	expired, err := model.Query[models.Request]().WhereIn("state", live).WhereNotNull("expires_at").WhereLe("expires_at", now).Get(ctx)
	if err != nil {
		return err
	}
	for _, req := range expired {
		if _, err := queue.Dispatch(ctx, Remove{RequestID: req.ID, Reason: "The request expired."}); err != nil {
			return err
		}
	}

	upcoming, err := model.Query[models.Request]().
		WhereIn("state", []lifecycle.State{lifecycle.PROpen, lifecycle.Active}).
		WhereNotNull("expires_at").
		WhereGt("expires_at", now).
		WhereLe("expires_at", now.Add(7*expiry.Day)).
		Get(ctx)
	if err != nil {
		return err
	}
	for i := range upcoming {
		if err := remind(ctx, &upcoming[i], now); err != nil {
			return err
		}
	}
	return nil
}

func remind(ctx context.Context, req *models.Request, now time.Time) error {
	days := expiry.ReminderDue(*req.ExpiresAt, now, req.Reminded7dAt != nil, req.Reminded1dAt != nil)
	if days == 0 {
		return nil
	}
	column, event := "reminded_7d_at", "reminder_7d"
	if days == 1 {
		column, event = "reminded_1d_at", "reminder_1d"
	}
	values := db.Values{column: now}
	if days == 1 {
		values["reminded_7d_at"] = now
	}
	msg := fmt.Sprintf("Request #%d \"%s\" expires %s. Extend it or let Tofy remove it.", req.ID, req.Title, req.ExpiresAt.UTC().Format("2006-01-02 15:04 MST"))
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, req, values); err != nil {
			return err
		}
		item := models.InboxItem{UserID: req.RequesterID, RequestID: req.ID, Kind: event, Message: msg}
		if err := model.Create(ctx, &item); err != nil {
			return err
		}
		return Record(ctx, req, nil, models.NoteEvent, fmt.Sprintf("Reminder sent: %d day(s) left.", days))
	})
	if err != nil {
		return err
	}
	Notify(ctx, req, event)
	return nil
}

// ReconcileAll queues a reconcile of every request the git host can still change.
func ReconcileAll(ctx context.Context) error {
	open := []lifecycle.State{lifecycle.PROpen, lifecycle.Active, lifecycle.RemovalPROpen}
	ids, err := model.Query[models.Request]().WhereIn("state", open).Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := queue.Dispatch(ctx, Reconcile{RequestID: id}); err != nil {
			return err
		}
	}
	return nil
}
