package templating

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

func f(v float64) *float64 { return &v }

func rdsSpec() Spec {
	return Spec{
		PathPattern: "aws/rds/replicas/{{ .Vars.name | slug }}/",
		Files: []File{
			{Name: "main.tf", Content: `module "replica" {
  source         = "./modules/rds-replica"
  name           = {{ quote .Vars.name }}
  instance_class = "{{ .Vars.instance_class }}"
  tags           = { owner = "${var.owner}", created = "{{ now.Format "2006-01-02" }}" }
  %{ if var.enabled }on%{ endif }
}
`},
			{Name: "{{ .Vars.name }}.auto.tfvars", Content: `zones = "{{ join "," .Vars.zones }}"
size  = {{ .Vars.size }}
`},
		},
		PullRequest: PullRequest{Title: "Add replica {{ .Vars.name | upper }}", Body: "By {{ .Request.RequesterEmail }}"},
	}
}

func rdsData() Data {
	return Data{
		Vars:     map[string]any{"name": "Orders DB", "instance_class": "db.t4g.large", "zones": []string{"a", "b"}, "size": int64(100)},
		Request:  RequestData{ID: 7, RequesterEmail: "dev@example.com"},
		Template: TemplateData{Name: "RDS Read Replica"},
	}
}

func TestRenderPathsAndFiles(t *testing.T) {
	out, err := Render(rdsSpec(), rdsData(), now)
	if err != nil {
		t.Fatal(err)
	}
	if out.BasePath != "aws/rds/replicas/orders-db/" {
		t.Fatalf("base path %q", out.BasePath)
	}
	if len(out.Files) != 2 || out.Files[0].Path != "aws/rds/replicas/orders-db/main.tf" || out.Files[1].Path != "aws/rds/replicas/orders-db/Orders DB.auto.tfvars" {
		t.Fatalf("paths %+v", out.Files)
	}
	main := out.Files[0].Content
	for _, want := range []string{`name           = "Orders DB"`, `"${var.owner}"`, `%{ if var.enabled }on%{ endif }`, `created = "2026-03-04"`} {
		if !strings.Contains(main, want) {
			t.Errorf("main.tf lacks %s:\n%s", want, main)
		}
	}
	if !strings.Contains(out.Files[1].Content, `zones = "a,b"`) || !strings.Contains(out.Files[1].Content, "size  = 100\n") {
		t.Errorf("tfvars: %s", out.Files[1].Content)
	}
	if out.Title != "Add replica ORDERS DB" || out.Body != "By dev@example.com" {
		t.Errorf("pr text %q %q", out.Title, out.Body)
	}
}

func TestRenderMissingKeyFails(t *testing.T) {
	spec := rdsSpec()
	spec.Files[0].Content = "{{ .Vars.nope }}"
	if _, err := Render(spec, rdsData(), now); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("expected missing key error, got %v", err)
	}
}

func TestRenderRejectsEscapingPaths(t *testing.T) {
	for _, pattern := range []string{"/etc/{{ .Vars.name }}", "../{{ .Vars.name }}", "a/../../b", "{{ \"\" }}"} {
		spec := rdsSpec()
		spec.PathPattern = pattern
		if _, err := Render(spec, rdsData(), now); err == nil {
			t.Errorf("pattern %q should fail", pattern)
		}
	}
	spec := rdsSpec()
	spec.Files[1].Name = "../x.tf"
	if _, err := Render(spec, rdsData(), now); err == nil {
		t.Error("file name escaping the base should fail")
	}
}

func TestRenderFuncs(t *testing.T) {
	spec := Spec{PathPattern: "x/", Files: []File{{Name: "a", Content: `{{ default "fallback" .Vars.empty }}|{{ lower "AbC" }}|{{ slug "Hello, World!" }}|{{ .Vars.zones | join "-" }}`}}}
	out, err := Render(spec, Data{Vars: map[string]any{"empty": "", "zones": []string{"x", "y"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Files[0].Content; got != "fallback|abc|hello-world|x-y" {
		t.Fatalf("got %q", got)
	}
}

func TestValues(t *testing.T) {
	vars := []Variable{
		{Name: "name", Type: String, Required: true, Validation: Validation{Regex: `^[a-z][a-z0-9-]*$`, Max: f(20)}},
		{Name: "instance_class", Type: Enum, Default: "db.t4g.medium", Validation: Validation{AllowedValues: []string{"db.t4g.medium", "db.t4g.large"}}},
		{Name: "size", Type: Number, Validation: Validation{Min: f(20), Max: f(500)}},
		{Name: "public", Type: Bool},
		{Name: "zones", Type: List, Required: true, Validation: Validation{Max: f(3)}},
	}

	vals, errs := Values(vars, map[string]any{"name": "orders", "size": "100", "public": "true", "zones": "a, b"})
	if len(errs) != 0 {
		t.Fatalf("unexpected errors %v", errs)
	}
	if vals["instance_class"] != "db.t4g.medium" || vals["size"] != int64(100) || vals["public"] != true {
		t.Fatalf("values %v", vals)
	}
	if z := vals["zones"].([]string); len(z) != 2 || z[1] != "b" {
		t.Fatalf("zones %v", vals["zones"])
	}

	_, errs = Values(vars, map[string]any{"name": "Bad Name", "instance_class": "db.x", "size": 1000.0, "public": "maybe", "zones": []any{"a", "b", "c", "d"}})
	for _, k := range []string{"name", "instance_class", "size", "public", "zones"} {
		if errs[k] == "" {
			t.Errorf("expected error on %s, got %v", k, errs)
		}
	}

	_, errs = Values(vars, map[string]any{})
	if errs["name"] == "" || errs["zones"] == "" || errs["size"] != "" {
		t.Errorf("missing required: %v", errs)
	}
}

func TestSpecCheck(t *testing.T) {
	spec := rdsSpec()
	spec.Target = Target{ConnectionID: 1, Repo: "infra/terraform", BaseBranch: "main"}
	spec.Variables = []Variable{{Name: "name", Type: String}}
	if errs := spec.Check(); len(errs) != 0 {
		t.Fatalf("valid spec: %v", errs)
	}
	spec.Variables = append(spec.Variables, Variable{Name: "name", Type: String}, Variable{Name: "1x", Type: "weird"}, Variable{Name: "e", Type: Enum})
	spec.Target.Repo = "norepo"
	errs := spec.Check()
	for _, k := range []string{"spec.variables.1.name", "spec.variables.2.name", "spec.variables.2.type", "spec.variables.3.type", "spec.target.repo"} {
		if errs[k] == "" {
			t.Errorf("expected %s in %v", k, errs)
		}
	}
}

func TestSpecCheckRejectsCIDirectories(t *testing.T) {
	spec := rdsSpec()
	spec.Target = Target{ConnectionID: 1, Repo: "infra/terraform", BaseBranch: "main"}
	for pattern, bad := range map[string]bool{
		".github/workflows/":         true,
		"./.GITEA/{{ .Vars.name }}/": true,
		".forgejo/":                  true,
		".github{{ .Vars.name }}/":   false,
		"rds/.github/":               false,
	} {
		spec.PathPattern = pattern
		if got := spec.Check()["spec.path_pattern"] != ""; got != bad {
			t.Errorf("%s: path_pattern error = %v, want %v", pattern, got, bad)
		}
	}
}

func TestRenderRejectsCIDirectories(t *testing.T) {
	for _, pattern := range []string{".github/workflows/", ".Forgejo/x/", "./.gitea/{{ .Vars.name }}/"} {
		spec := rdsSpec()
		spec.PathPattern = pattern
		if _, err := Render(spec, rdsData(), now); err == nil || !strings.Contains(err.Error(), "CI configuration") {
			t.Errorf("%s: want a CI directory error, got %v", pattern, err)
		}
	}
	spec := rdsSpec()
	spec.PathPattern = "infra/.github/"
	if _, err := Render(spec, rdsData(), now); err != nil {
		t.Errorf("a nested .github is not CI configuration: %v", err)
	}
}

func TestRenderCapsOutput(t *testing.T) {
	spec := rdsSpec()
	spec.Files = []File{{Name: "main.tf", Content: "{{ range 2000000000 }}" + strings.Repeat("x", 64) + "{{ end }}"}}
	if _, err := Render(spec, rdsData(), now); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}

	half := strings.Repeat("x", MaxRenderedBytes/2+1)
	spec.Files = []File{{Name: "a.tf", Content: half}, {Name: "b.tf", Content: half}}
	if _, err := Render(spec, rdsData(), now); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("the cap must cover all files together, got %v", err)
	}

	spec.Files = []File{{Name: "a.tf", Content: half}}
	if _, err := Render(spec, rdsData(), now); err != nil {
		t.Fatalf("output under the cap must render: %v", err)
	}
}

func TestRenderBoundsLoopsAndTemplateCalls(t *testing.T) {
	spec := rdsSpec()
	for name, content := range map[string]string{
		"empty range":    "{{ range 2000000000 }}{{ end }}",
		"range on a var": "{{ range .Vars.count }}{{ end }}",
		"nested ranges":  "{{ range 50000 }}{{ range 50000 }}{{ end }}{{ end }}",
		"recursion":      `{{ define "a" }}{{ if . }}{{ template "a" (slice . 1) }}{{ template "a" (slice . 1) }}{{ end }}{{ end }}{{ template "a" "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" }}`,
	} {
		spec.Files = []File{{Name: "main.tf", Content: content}}
		data := rdsData()
		data.Vars["count"] = int64(1 << 52)
		start := time.Now()
		if _, err := Render(spec, data, now); !errors.Is(err, ErrTooManySteps) {
			t.Errorf("%s: want ErrTooManySteps, got %v", name, err)
		}
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%s: took %s", name, took)
		}
	}

	spec.Files = []File{{Name: "main.tf", Content: `{{ range $i, $s := .Vars.subnets }}{{ $i }}={{ $s }} {{ end }}{{ range 3 }}.{{ end }}`}}
	data := rdsData()
	data.Vars["subnets"] = []string{"a", "b"}
	out, err := Render(spec, data, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Files[0].Content; got != "0=a 1=b ..." {
		t.Fatalf("got %q", got)
	}
}

func TestRenderRejectsTitlesAndPathsTheDatabaseCannotHold(t *testing.T) {
	spec := rdsSpec()
	spec.PullRequest.Title = strings.Repeat("é", MaxTitleLength)
	if _, err := Render(spec, rdsData(), now); err != nil {
		t.Fatalf("a title at the limit must render: %v", err)
	}
	spec.PullRequest.Title += "x"
	if _, err := Render(spec, rdsData(), now); err == nil {
		t.Fatal("want an error for a long title")
	}

	spec = rdsSpec()
	spec.PathPattern = strings.Repeat("a", MaxTitleLength) + "/"
	if _, err := Render(spec, rdsData(), now); err == nil {
		t.Fatal("want an error for a long base path")
	}
}
