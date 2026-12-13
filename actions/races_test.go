package actions_test

import (
	"context"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/expiry"
	"app/models"
	"app/templating"
	"app/tests"
)

func request(t *testing.T) (context.Context, models.Request) {
	t.Helper()
	client := tests.New(t)
	queuetest.New(client)
	ctx := client.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	conn := models.GitConnection{Name: "forge", Provider: models.Forgejo, BaseURL: "https://git.example.com",
		Credentials: crypt.Encrypted[models.Credentials]{}, WebhookSecret: crypt.Encrypted[string]{Value: "s"}}
	must(model.Create(ctx, &conn))
	user := models.User{Sub: "dev", Email: "dev@example.com", Name: "dev", Groups: db.JSON[[]string]{V: []string{}}}
	must(model.Create(ctx, &user))
	ttl := 30
	tmpl, err := actions.SaveTemplate(ctx, nil, actions.TemplateInput{
		Slug: "replica", Name: "Replica", OwnerGroup: "devops",
		Spec: templating.Spec{
			Target:      templating.Target{ConnectionID: conn.ID, Repo: "org/infra", BaseBranch: "main"},
			PathPattern: "rds/{{ .Vars.name }}/",
			Files:       []templating.File{{Name: "main.tf", Content: "x"}},
			Variables:   []templating.Variable{{Name: "name", Label: "Name", Type: templating.String, Required: true}},
			Expiry:      expiry.Policy{DefaultTTLDays: &ttl, Extendable: true},
		},
	}, &user, false)
	must(err)
	version, err := actions.CurrentVersion(ctx, *tmpl)
	must(err)
	req, errs, err := actions.Submit(ctx, *tmpl, version, &user, map[string]any{"name": "orders"}, &ttl)
	must(err)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	return ctx, *req
}

func TestTwoSweepsLoadingTheSameRequestSendOneReminder(t *testing.T) {
	ctx, req := request(t)
	soon := time.Now().Add(6 * expiry.Day)
	if err := model.Update(ctx, &req, db.Values{"expires_at": soon}); err != nil {
		t.Fatal(err)
	}
	a, b := req, req
	for _, r := range []*models.Request{&a, &b} {
		if err := actions.Remind(ctx, r, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	n, err := model.Query[models.InboxItem]().WhereEq("request_id", req.ID).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("want one reminder, got %d", n)
	}
}

func TestStableBranchLosingARaceUsesTheWinnersBranch(t *testing.T) {
	ctx, req := request(t)
	stale := req
	winner, err := actions.StableBranch(ctx, &req, "branch", func(r *models.Request) *string { return r.Branch }, "tofy/request-1")
	if err != nil {
		t.Fatal(err)
	}
	got, err := actions.StableBranch(ctx, &stale, "branch", func(r *models.Request) *string { return r.Branch }, "tofy/request-1")
	if err != nil {
		t.Fatal(err)
	}
	if got != winner {
		t.Fatalf("the loser got %q, the winner %q", got, winner)
	}
	fresh, err := model.Find[models.Request](ctx, req.ID)
	if err != nil {
		t.Fatal(err)
	}
	if *fresh.Branch != winner {
		t.Fatalf("the loser overwrote the branch: %q", *fresh.Branch)
	}
}
