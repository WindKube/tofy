package feature_test

import (
	"errors"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/lifecycle"
	"app/models"
)

func expire(w *world, req models.Request) models.Request {
	w.t.Helper()
	w.must(model.Update(w.ctx, &req, db.Values{"expires_at": time.Now().Add(-time.Minute)}))
	return req
}

func TestSweepQueuesOneRemovalPerExpiredRequest(t *testing.T) {
	w := setup(t)
	queued := queuetest.New(w.client)
	req := expire(w, w.active("orders"))

	for range 3 {
		w.must(actions.SweepExpiry(w.ctx))
	}
	queued.AssertPushedTimes[actions.Remove](1)
	if w.reload(req).RemovalQueuedAt == nil {
		t.Fatal("the sweep must mark the removal as queued")
	}

	w.must(actions.Remove{RequestID: req.ID}.Failed(w.ctx, errors.New("git host down")))
	if w.reload(req).RemovalQueuedAt != nil {
		t.Fatal("a failed removal must clear the marker")
	}
	w.must(actions.SweepExpiry(w.ctx))
	queued.AssertPushedTimes[actions.Remove](2)
}

func TestSweepRetriesARemovalWhoseWorkerDied(t *testing.T) {
	w := setup(t)
	queued := queuetest.New(w.client)
	expire(w, w.active("orders"))
	w.must(actions.SweepExpiry(w.ctx))

	w.client.Travel(actions.RemovalQueueTimeout + time.Minute)
	w.must(actions.SweepExpiry(w.ctx))
	queued.AssertPushedTimes[actions.Remove](2)
}

func TestMoveIsConditionalOnTheCurrentState(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	req := w.active("orders")
	stale := req

	w.must(actions.Move(w.ctx, &req, lifecycle.Removed, nil, "first", nil))
	if err := actions.Move(w.ctx, &stale, lifecycle.RemovalPROpen, nil, "second", nil); !errors.Is(err, actions.ErrStale) {
		t.Fatalf("want ErrStale, got %v", err)
	}
	w.wantState(req, lifecycle.Removed)
	if n := len(w.events(req, models.StateChange)); n != 3 {
		t.Fatalf("the stale move must not write an audit entry: %d state events", n)
	}
}

func TestParallelRemovalsOpenOnePR(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	req := w.active("orders")
	open := w.git.OpenPRs()

	job := actions.Remove{RequestID: req.ID, Reason: "test"}
	w.client.Attempt(job).AssertSucceeded()
	w.client.Attempt(job).AssertSucceeded()

	w.wantState(req, lifecycle.RemovalPROpen)
	if got := w.git.OpenPRs() - open; got != 1 {
		t.Fatalf("want one removal PR, got %d", got)
	}
}

func TestExpiredRemovalSkipsARequestThatWasExtended(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	req := w.active("orders")

	w.client.Attempt(actions.Remove{RequestID: req.ID, Reason: "The request expired.", Expired: true}).AssertSucceeded()
	w.wantState(req, lifecycle.Active)
}
