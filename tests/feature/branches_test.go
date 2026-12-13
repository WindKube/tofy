package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/queuetest"

	"app/actions"
	"app/lifecycle"
)

func TestRetriedOpenPRReusesItsBranch(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	req := w.submit("orders")
	w.git.FailOpenPR(2)

	w.client.Attempt(actions.OpenPR{RequestID: req.ID}).AssertFailed()
	branch := *w.reload(req).Branch
	if !strings.HasPrefix(branch, "tofy/request-") {
		t.Fatalf("branch %q", branch)
	}
	w.client.Attempt(actions.OpenPR{RequestID: req.ID}, queuetest.Number(2)).AssertFailed()
	w.client.Attempt(actions.OpenPR{RequestID: req.ID}, queuetest.Number(3)).AssertSucceeded()

	req = w.wantState(req, lifecycle.PROpen)
	if *req.Branch != branch || w.git.Commits != 1 || len(w.git.Branches()) != 1 {
		t.Fatalf("want one commit on %s, got %d commits on %v (request branch %s)", branch, w.git.Commits, w.git.Branches(), *req.Branch)
	}
	if prs := w.git.PRs(); len(prs) != 1 || prs[0].Head != branch {
		t.Fatalf("PRs: %+v", prs)
	}
	if n := len(w.events(req, "error")); n != 1 {
		t.Fatalf("the same error twice should be recorded once, got %d", n)
	}
}

func TestRetriedRemovalReusesItsBranch(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	req := w.active("orders")
	commits := w.git.Commits
	w.git.FailOpenPR(1)

	job := actions.Remove{RequestID: req.ID, Reason: "test"}
	w.client.Attempt(job).AssertFailed()
	branch := *w.reload(req).RemovalBranch
	w.client.Attempt(job, queuetest.Number(2)).AssertSucceeded()

	req = w.wantState(req, lifecycle.RemovalPROpen)
	if *req.RemovalBranch != branch || w.git.Commits != commits+1 {
		t.Fatalf("want one removal commit on %s, got %d (branch now %s)", branch, w.git.Commits-commits, *req.RemovalBranch)
	}
	if !strings.HasPrefix(branch, "tofy/remove-") || w.git.OpenPRs() != 1 {
		t.Fatalf("branch %s, open PRs %d", branch, w.git.OpenPRs())
	}
}

func TestARetryPicksUpThePROpenedBeforeAWorkerDied(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	req := w.submit("orders")
	w.git.LoseOpenPRResponse(1)

	w.client.Attempt(actions.OpenPR{RequestID: req.ID}).AssertFailed()
	w.client.Attempt(actions.OpenPR{RequestID: req.ID}, queuetest.Number(2)).AssertSucceeded()

	req = w.wantState(req, lifecycle.PROpen)
	if prs := w.git.PRs(); len(prs) != 1 || *req.PRNumber != prs[0].Number {
		t.Fatalf("want the request to track the one PR, got %+v (request PR %v)", prs, req.PRNumber)
	}
}

func TestARetriedRemovalPicksUpThePROpenedBeforeAWorkerDied(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	req := w.active("orders")
	open := w.git.OpenPRs()
	w.git.LoseOpenPRResponse(1)

	job := actions.Remove{RequestID: req.ID, Reason: "test"}
	w.client.Attempt(job).AssertFailed()
	w.client.Attempt(job, queuetest.Number(2)).AssertSucceeded()

	req = w.wantState(req, lifecycle.RemovalPROpen)
	if got := w.git.OpenPRs() - open; got != 1 {
		t.Fatalf("want one removal PR, got %d", got)
	}
}
