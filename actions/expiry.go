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
	expired, err := model.Query[models.Request]().
		WhereIn("state", live).
		WhereNotNull("expires_at").
		WhereLe("expires_at", now).
		WhereGroup(removalNotQueued(now)).
		Get(ctx)
	if err != nil {
		return err
	}
	for _, req := range expired {
		if _, err := QueueRemoval(ctx, req, Remove{RequestID: req.ID, Reason: "The request expired.", Expired: true}); err != nil {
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

// RemovalQueueTimeout is how long a queued removal blocks another one. A Remove job
// clears the marker when it gives up, so this only matters if a worker dies mid-job.
const RemovalQueueTimeout = time.Hour

func removalNotQueued(now time.Time) func(q *model.Builder[models.Request]) *model.Builder[models.Request] {
	return func(q *model.Builder[models.Request]) *model.Builder[models.Request] {
		return q.WhereNull("removal_queued_at").OrWhereLt("removal_queued_at", now.Add(-RemovalQueueTimeout))
	}
}

// QueueRemoval marks req as having a removal queued and dispatches job, unless a
// removal is already queued. Of two schedulers or clicks racing, one wins.
func QueueRemoval(ctx context.Context, req models.Request, job Remove) (bool, error) {
	now := clock.Now(ctx)
	queued := false
	err := db.Transaction(ctx, func(ctx context.Context) error {
		n, err := model.Query[models.Request]().WhereEq("id", req.ID).WhereGroup(removalNotQueued(now)).Update(ctx, db.Values{"removal_queued_at": now})
		if err != nil || n == 0 {
			return err
		}
		queued = true
		_, err = queue.Dispatch(ctx, job)
		return err
	})
	return queued && err == nil, err
}

// remind sends the due reminder once, even when two schedulers sweep at the same time.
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
	sent := false
	err := db.Transaction(ctx, func(ctx context.Context) error {
		n, err := model.Query[models.Request]().WhereEq("id", req.ID).WhereNull(column).Update(ctx, values)
		if err != nil || n == 0 {
			return err
		}
		sent = true
		item := models.InboxItem{UserID: req.RequesterID, RequestID: req.ID, Kind: event, Message: msg}
		if err := model.Create(ctx, &item); err != nil {
			return err
		}
		return Record(ctx, req, nil, models.NoteEvent, fmt.Sprintf("Reminder sent: %d day(s) left.", days))
	})
	if err != nil || !sent {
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
