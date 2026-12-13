package feature_test

import (
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/models"
	"app/templating"
)

func templateBody(w *world, spec templating.Spec) map[string]any {
	return map[string]any{"slug": w.tmpl.Slug, "name": "Replica", "owner_group": "devops", "spec": spec}
}

func TestOwnersCannotChangeTheTarget(t *testing.T) {
	w := setup(t)
	other := models.GitConnection{Name: "other", Provider: models.Forgejo, BaseURL: "https://other.example.com"}
	other.Credentials.Value.Token, other.WebhookSecret.Value = "t", "s"
	w.must(model.Create(w.ctx, &other))

	spec := w.version.Spec.V
	spec.Description = "edited by the owner"
	spec.Target = templating.Target{ConnectionID: other.ID, Repo: "org/secrets", BaseBranch: "prod"}
	body := templateBody(w, spec)
	body["owner_group"] = "everyone"

	w.client.ActingAs(&w.owner).PutJSON("/templates/"+itoa(w.tmpl.ID), body).AssertRedirect("/templates/" + itoa(w.tmpl.ID) + "/edit")

	current := w.currentVersion()
	if current.Version != 2 || current.Spec.V.Description != "edited by the owner" {
		t.Fatalf("the owner's other edits should be saved: v%d %q", current.Version, current.Spec.V.Description)
	}
	if current.Spec.V.Target != w.version.Spec.V.Target || current.OwnerGroup != "devops" {
		t.Fatalf("target and owner group must stay: %+v, %s", current.Spec.V.Target, current.OwnerGroup)
	}

	w.client.ActingAs(&w.admin).PutJSON("/templates/"+itoa(w.tmpl.ID), templateBody(w, spec)).AssertRedirect("/templates/" + itoa(w.tmpl.ID) + "/edit")
	if got := w.currentVersion().Spec.V.Target; got != spec.Target {
		t.Fatalf("admins may change the target, got %+v", got)
	}
}

func TestTemplatesCannotWriteCIConfiguration(t *testing.T) {
	w := setup(t)
	spec := w.version.Spec.V
	spec.PathPattern = ".github/workflows/"
	w.client.ActingAs(&w.admin).PutJSON("/templates/"+itoa(w.tmpl.ID), templateBody(w, spec)).AssertStatus(http.StatusUnprocessableEntity)
	if w.currentVersion().Version != 1 {
		t.Fatal("the template must not be saved")
	}

	queuetest.New(w.client)
	spec.PathPattern = "{{ .Vars.name }}/"
	_, err := actions.SaveTemplate(w.ctx, &w.tmpl, actions.TemplateInput{Slug: w.tmpl.Slug, Name: "Replica", OwnerGroup: "devops", Spec: spec}, &w.admin, false)
	w.must(err)
	w.tmpl = w.reloadTemplate()
	w.version = w.currentVersion()
	ttl := 30
	_, errs, err := actions.Submit(w.ctx, w.tmpl, w.version, &w.requester, map[string]any{"name": ".github"}, &ttl)
	w.must(err)
	if errs["render"] == "" {
		t.Fatalf("a request rendering into .github must be refused, got %v", errs)
	}
}

func TestTemplatePreviewNeedsTemplateRights(t *testing.T) {
	w := setup(t)
	spec := w.version.Spec.V
	body := map[string]any{"spec": spec, "name": "Replica", "vars": map[string]any{"name": "orders"}}

	w.client.ActingAs(&w.requester).PostJSON("/templates/preview", body).AssertStatus(http.StatusForbidden)
	w.client.ActingAs(&w.owner).PostJSON("/templates/preview", body).AssertStatus(http.StatusForbidden)

	body["template_id"] = w.tmpl.ID
	w.client.ActingAs(&w.requester).PostJSON("/templates/preview", body).AssertStatus(http.StatusForbidden)
	w.client.ActingAs(&w.owner).PostJSON("/templates/preview", body).AssertOK()
	w.client.ActingAs(&w.admin).PostJSON("/templates/preview", body).AssertOK()
}

func TestTemplatePreviewCapsTheOutput(t *testing.T) {
	w := setup(t)
	spec := w.version.Spec.V
	spec.Files = []templating.File{{Name: "main.tf", Content: "{{ range 2000000000 }}" + strings.Repeat("x", 64) + "{{ end }}"}}
	body := map[string]any{"spec": spec, "name": "Replica", "vars": map[string]any{"name": "orders"}}

	w.client.ActingAs(&w.admin).PostJSON("/templates/preview", body).AssertOK().AssertJSONPath("error", "main.tf: "+templating.ErrTooLarge.Error())
}
