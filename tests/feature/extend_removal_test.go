package feature_test

import (
	"slices"
	"testing"

	"go.laravel.com/queuetest"

	"app/actions"
	"app/lifecycle"
	"app/models"
)

// expiredWithRemovalPR is an expired request whose removal PR the sweep opened.
func expiredWithRemovalPR(w *world, queued *queuetest.Fake) models.Request {
	w.t.Helper()
	req := expire(w, w.active("orders"))
	w.must(actions.SweepExpiry(w.ctx))
	w.client.Attempt(actions.Remove{RequestID: req.ID, Reason: "The request expired.", Expired: true}).AssertSucceeded()
	req = w.wantState(req, lifecycle.RemovalPROpen)
	if !req.RemovalExpired {
		w.t.Fatal("a removal opened on expiry must say so")
	}
	return req
}

func TestExtendingAnExpiredRequestWithdrawsItsRemovalPR(t *testing.T) {
	w := setup(t)
	queued := queuetest.New(w.client)
	req := expiredWithRemovalPR(w, queued)
	removalPR := *req.RemovalPRNumber

	ttl := 60
	w.must(actions.ChangeExpiry(w.ctx, &req, &w.requester, &ttl))
	queued.AssertPushed(func(j queuetest.Job[actions.CancelRemoval]) bool { return j.Job.RequestID == req.ID })
	w.client.Attempt(actions.CancelRemoval{RequestID: req.ID, ActorID: &w.requester.ID}).AssertSucceeded()

	req = w.wantState(req, lifecycle.Active)
	if req.RemovalExpired {
		t.Fatal("removal_expired must be cleared")
	}
	if !slices.Contains(w.git.Closed, removalPR) {
		t.Fatalf("removal PR #%d should be closed, closed: %v", removalPR, w.git.Closed)
	}
	if req.RemovalPRNumber != nil || req.RemovalPRURL != nil || req.RemovalBranch != nil || req.RemovalOpenedAt != nil || req.RemovalQueuedAt != nil {
		t.Fatalf("removal columns must be cleared: %+v", req)
	}

	w.must(actions.SweepExpiry(w.ctx))
	queued.AssertPushedTimes[actions.Remove](1)
}

func TestAnExpiryInThePastKeepsTheRemovalPR(t *testing.T) {
	w := setup(t)
	queued := queuetest.New(w.client)
	req := expiredWithRemovalPR(w, queued)

	ttl := 1
	req.CreatedAt = req.CreatedAt.AddDate(0, 0, -5)
	if err := actions.ChangeExpiry(w.ctx, &req, &w.requester, &ttl); err == nil {
		t.Fatal("an expiry in the past must be refused")
	}
	queued.AssertNotPushed[actions.CancelRemoval]()
	w.wantState(req, lifecycle.RemovalPROpen)
}

func TestClosingARemovalPRByHandKeepsAnUnexpiredRequest(t *testing.T) {
	w := setup(t)
	queued := queuetest.New(w.client)
	req := w.active("orders")
	w.client.Attempt(actions.Remove{RequestID: req.ID, Reason: "Remove now"}).AssertSucceeded()
	req = w.wantState(req, lifecycle.RemovalPROpen)

	w.must(actions.PRClosed(w.ctx, &req, true, false))
	w.wantState(req, lifecycle.Active)
	w.must(actions.SweepExpiry(w.ctx))
	queued.AssertNotPushed[actions.Remove]()
}

func TestClosingAnExpiredRequestsRemovalPRByHandQueuesOneNewRemoval(t *testing.T) {
	w := setup(t)
	queued := queuetest.New(w.client)
	req := expiredWithRemovalPR(w, queued)

	w.must(actions.PRClosed(w.ctx, &req, true, false))
	req = w.wantState(req, lifecycle.Active)
	if req.RemovalQueuedAt != nil {
		t.Fatal("closing the removal PR must clear the queued marker")
	}
	queued.AssertPushedTimes[actions.Remove](1)
	w.must(actions.SweepExpiry(w.ctx))
	w.must(actions.SweepExpiry(w.ctx))
	queued.AssertPushedTimes[actions.Remove](2)
}

func TestARemovalPRCloseSeenTwiceAppliesOnce(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	req := w.active("orders")
	w.client.Attempt(actions.Remove{RequestID: req.ID, Reason: "Remove now"}).AssertSucceeded()
	req = w.wantState(req, lifecycle.RemovalPROpen)
	webhook, reconcile := req, req

	w.must(actions.PRClosed(w.ctx, &webhook, true, true))
	w.must(actions.PRClosed(w.ctx, &reconcile, true, true))
	w.wantState(req, lifecycle.Removed)
	if n := len(w.events(req, models.StateChange)); n != 4 {
		t.Fatalf("want 4 state changes, got %d", n)
	}
}

func TestChangingTheExpiryKeepsARemoveNowPR(t *testing.T) {
	w := setup(t)
	queued := queuetest.New(w.client)
	req := w.active("orders")
	_, err := actions.QueueRemoval(w.ctx, req, actions.Remove{RequestID: req.ID, ActorID: &w.owner.ID, Reason: "Remove now"})
	w.must(err)
	w.client.Attempt(actions.Remove{RequestID: req.ID, ActorID: &w.owner.ID, Reason: "Remove now"}).AssertSucceeded()
	req = w.wantState(req, lifecycle.RemovalPROpen)
	if req.RemovalExpired {
		t.Fatal("a Remove now PR was not opened by expiry")
	}

	ttl := 60
	w.must(actions.ChangeExpiry(w.ctx, &req, &w.requester, &ttl))
	queued.AssertNotPushed[actions.CancelRemoval]()
	w.client.Attempt(actions.CancelRemoval{RequestID: req.ID}).AssertSucceeded()
	req = w.wantState(req, lifecycle.RemovalPROpen)
	if len(w.git.Closed) != 0 {
		t.Fatalf("the removal PR must stay open, closed: %v", w.git.Closed)
	}
}

func TestChangingTheExpiryKeepsAQueuedRemovalClaimed(t *testing.T) {
	w := setup(t)
	queued := queuetest.New(w.client)
	req := w.active("orders")
	job := actions.Remove{RequestID: req.ID, ActorID: &w.owner.ID, Reason: "Remove now"}
	if ok, err := actions.QueueRemoval(w.ctx, req, job); err != nil || !ok {
		t.Fatalf("first claim: %v %v", ok, err)
	}

	ttl := 60
	w.must(actions.ChangeExpiry(w.ctx, &req, &w.requester, &ttl))
	if ok, err := actions.QueueRemoval(w.ctx, req, job); err != nil || ok {
		t.Fatalf("a second Remove now must not be queued: %v %v", ok, err)
	}
	queued.AssertPushedTimes[actions.Remove](1)
}
