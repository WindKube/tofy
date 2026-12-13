package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/gitprovider"
	"app/lifecycle"
	"app/models"
)

func TestCancellingWhileOpenPRRunsClosesThePRItOpened(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	req := w.submit("orders")
	w.git.BeforeOpenPR = func() {
		pending := w.reload(req)
		w.must(actions.Move(w.ctx, &pending, lifecycle.Cancelled, &w.requester, "Cancelled before a PR was opened.", nil))
	}

	w.client.Attempt(actions.OpenPR{RequestID: req.ID}).AssertSucceeded()

	req = w.wantState(req, lifecycle.Cancelled)
	if w.git.OpenPRs() != 0 || len(w.git.Closed) != 1 {
		t.Fatalf("the PR opened after the cancel must be closed: %d open, closed %v", w.git.OpenPRs(), w.git.Closed)
	}
	if req.PRNumber != nil {
		t.Fatalf("a cancelled request must not track the PR, got #%d", *req.PRNumber)
	}
}

func TestARetryClosesThePRACancelledRequestLeftOpen(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	req := w.submit("orders")
	branch := "tofy/request-" + itoa(req.ID) + "-abc123"
	w.must(model.Update(w.ctx, &req, db.Values{"branch": branch}))
	w.must(w.git.CommitFiles(w.ctx, req.Repo, req.BaseBranch, branch, "test", []gitprovider.Change{{Path: "rds/orders/main.tf", Content: "x"}}))
	_, err := w.git.OpenPR(w.ctx, req.Repo, gitprovider.NewPR{Title: "t", Head: branch, Base: req.BaseBranch})
	w.must(err)
	w.must(actions.Move(w.ctx, &req, lifecycle.Cancelled, nil, "test", nil))

	w.client.Attempt(actions.OpenPR{RequestID: req.ID}, queuetest.Number(2)).AssertSucceeded()
	if w.git.OpenPRs() != 0 {
		t.Fatal("the orphaned PR must be closed")
	}
	w.client.Attempt(actions.OpenPR{RequestID: req.ID}, queuetest.Number(3)).AssertSucceeded()
	if len(w.git.Closed) != 1 {
		t.Fatalf("closed %v", w.git.Closed)
	}
}

func TestAFailedRequestReleasesItsPaths(t *testing.T) {
	w := setup(t)
	queuetest.New(w.client)
	failed := w.submit("orders")
	w.must(actions.Move(w.ctx, &failed, lifecycle.Failed, nil, "test", nil))

	next := w.submit("orders")
	w.client.Attempt(actions.OpenPR{RequestID: next.ID}).AssertSucceeded()
	w.wantState(next, lifecycle.PROpen)
}

func TestSlackTextEscapesTheTitle(t *testing.T) {
	w := setup(t)
	req := models.Request{ID: 9, Title: "<!channel> <https://evil.example|docs> & more"}
	text := actions.NotificationText(w.ctx, req, "pr_opened")
	if strings.Contains(text, "<!channel>") || strings.Contains(text, "<https://evil") {
		t.Fatalf("title not escaped: %s", text)
	}
	if !strings.Contains(text, "&lt;!channel&gt; &lt;https://evil.example|docs&gt; &amp; more") {
		t.Fatalf("text: %s", text)
	}
}
