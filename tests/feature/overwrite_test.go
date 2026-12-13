package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/lifecycle"
	"app/models"
)

func TestOpenPRRefusesFilesThatExistOnTheBaseBranch(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	w.git.Put("main", "rds/orders/main.tf", "hand-written")
	req := w.submit("orders")

	w.client.Attempt(actions.OpenPR{RequestID: req.ID}).AssertSucceeded()

	req = w.wantState(req, lifecycle.Failed)
	if req.Error == nil || !strings.Contains(*req.Error, "rds/orders/main.tf") {
		t.Fatalf("error should name the existing file, got %v", req.Error)
	}
	if w.git.Commits != 0 || len(w.git.PRs()) != 0 {
		t.Fatalf("nothing may be pushed: %d commits, %d PRs", w.git.Commits, len(w.git.PRs()))
	}
	if content, _, _ := w.git.ReadFile(w.ctx, "org/infra", "main", "rds/orders/main.tf"); string(content) != "hand-written" {
		t.Fatalf("existing file changed: %q", content)
	}
}

func TestSubmitRejectsPathsHeldByAnotherLiveRequest(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	first := w.submit("orders")

	ttl := 30
	_, errs, err := actions.Submit(w.ctx, w.tmpl, w.version, &w.requester, map[string]any{"name": "orders"}, &ttl)
	w.must(err)
	if !strings.Contains(errs["render"], "rds/orders/main.tf") {
		t.Fatalf("want a render error naming the held path, got %v", errs)
	}

	w.must(actions.Move(w.ctx, &first, lifecycle.Cancelled, nil, "test", nil))
	w.submit("orders")
}

func TestOpenPRYieldsToAnOlderRequestForTheSamePaths(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	first := w.submit("orders")
	racer := first
	racer.ID, racer.Branch = 0, nil
	w.must(model.Create(w.ctx, &racer))

	w.client.Attempt(actions.OpenPR{RequestID: racer.ID}).AssertSucceeded()
	racer = w.wantState(racer, lifecycle.Failed)
	if !strings.Contains(*racer.Error, "already holds") {
		t.Fatalf("error: %s", *racer.Error)
	}

	w.client.Attempt(actions.OpenPR{RequestID: first.ID}).AssertSucceeded()
	w.wantState(first, lifecycle.PROpen)
	if len(w.events(racer, models.ErrorEvent)) != 1 {
		t.Fatal("the refusal should be on the timeline once")
	}
}
