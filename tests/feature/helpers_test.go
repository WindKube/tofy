package feature_test

import (
	"context"
	"strconv"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/expiry"
	"app/lifecycle"
	"app/models"
	"app/services"
	"app/templating"
	"app/tests"
	"app/tests/fakegit"
)

type world struct {
	t         *testing.T
	client    *laraveltest.Client
	ctx       context.Context
	git       *fakegit.Host
	conn      models.GitConnection
	admin     models.User
	owner     models.User
	requester models.User
	tmpl      models.Template
	version   models.TemplateVersion
}

func setup(t *testing.T, with ...laraveltest.Option) *world {
	t.Helper()
	client := tests.New(t, with...)
	w := &world{t: t, client: client, ctx: client.Context(), git: fakegit.New()}
	services.From(w.ctx).Git.Override = w.git

	w.conn = models.GitConnection{
		Name: "forge", Provider: models.Forgejo, BaseURL: "https://git.example.com",
		Credentials:   crypt.Encrypted[models.Credentials]{Value: models.Credentials{Token: "test-token"}},
		WebhookSecret: crypt.Encrypted[string]{Value: "test-secret"},
	}
	w.must(model.Create(w.ctx, &w.conn))
	w.admin = w.user("admin@example.com", "tofy-admins")
	w.owner = w.user("owner@example.com", "devops")
	w.requester = w.user("dev@example.com", "backend")

	thirty, ninety := 30, 90
	saved, err := actions.SaveTemplate(w.ctx, nil, actions.TemplateInput{
		Slug: "replica", Name: "Replica", OwnerGroup: "devops",
		Spec: templating.Spec{
			AllowedGroups: []string{},
			Target:        templating.Target{ConnectionID: w.conn.ID, Repo: "org/infra", BaseBranch: "main"},
			PathPattern:   "rds/{{ .Vars.name }}/",
			Files:         []templating.File{{Name: "main.tf", Content: `name = "{{ .Vars.name }}"`}},
			Variables:     []templating.Variable{{Name: "name", Label: "Name", Type: templating.String, Required: true}},
			Expiry:        expiry.Policy{DefaultTTLDays: &thirty, MaxTTLDays: &ninety, Extendable: true},
		},
	}, &w.admin, false)
	w.must(err)
	w.tmpl = *saved
	w.version, err = actions.CurrentVersion(w.ctx, w.tmpl)
	w.must(err)
	return w
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) user(email string, groups ...string) models.User {
	w.t.Helper()
	u := models.User{Sub: email, Email: email, Name: email, Groups: db.JSON[[]string]{V: groups}}
	w.must(model.Create(w.ctx, &u))
	return u
}

// submit saves a request without running its OpenPR job.
func (w *world) submit(name string) models.Request {
	w.t.Helper()
	ttl := 30
	req, errs, err := actions.Submit(w.ctx, w.tmpl, w.version, &w.requester, map[string]any{"name": name}, &ttl)
	w.must(err)
	if len(errs) > 0 {
		w.t.Fatalf("submit %s: %v", name, errs)
	}
	return *req
}

func (w *world) reload(req models.Request) models.Request {
	w.t.Helper()
	fresh, err := model.Find[models.Request](w.ctx, req.ID)
	w.must(err)
	return fresh
}

func (w *world) wantState(req models.Request, want lifecycle.State) models.Request {
	w.t.Helper()
	fresh := w.reload(req)
	if fresh.State != want {
		msg := ""
		if fresh.Error != nil {
			msg = *fresh.Error
		}
		w.t.Fatalf("request %d is %s, want %s (error: %s)", req.ID, fresh.State, want, msg)
	}
	return fresh
}

// active opens and merges the creation PR of a new request.
func (w *world) active(name string) models.Request {
	w.t.Helper()
	req := w.submit(name)
	w.client.Attempt(actions.OpenPR{RequestID: req.ID}).AssertSucceeded()
	req = w.wantState(req, lifecycle.PROpen)
	w.git.Merge(*req.PRNumber)
	w.must(actions.PRClosed(w.ctx, &req, false, true))
	return w.wantState(req, lifecycle.Active)
}

func (w *world) events(req models.Request, kind models.EventKind) []models.RequestEvent {
	w.t.Helper()
	evs, err := model.Query[models.RequestEvent]().WhereEq("request_id", req.ID).WhereEq("kind", kind).OrderBy("id").Get(w.ctx)
	w.must(err)
	return evs
}

func itoa(id int64) string { return strconv.FormatInt(id, 10) }

func (w *world) reloadTemplate() models.Template {
	w.t.Helper()
	tmpl, err := model.Find[models.Template](w.ctx, w.tmpl.ID)
	w.must(err)
	return tmpl
}

func (w *world) currentVersion() models.TemplateVersion {
	w.t.Helper()
	v, err := actions.CurrentVersion(w.ctx, w.reloadTemplate())
	w.must(err)
	return v
}
