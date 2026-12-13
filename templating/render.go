package templating

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"text/template"
	"text/template/parse"
	"time"
	"unicode/utf8"
)

// Data is what placeholders see: {{ .Vars.name }}, {{ .Request.ID }}, {{ .Template.Name }}.
type Data struct {
	Vars     map[string]any
	Request  RequestData
	Template TemplateData
}

type RequestData struct {
	ID             int64
	RequesterEmail string
	RequesterName  string
}

type TemplateData struct {
	Name    string
	Slug    string
	Version int
}

type RenderedFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type Rendered struct {
	BasePath string         `json:"base_path"`
	Files    []RenderedFile `json:"files"`
	Title    string         `json:"title"`
	Body     string         `json:"body"`
}

// Render expands the path pattern, file names, file contents and PR text. Terraform's
// own ${} and %{} syntax is left alone because only {{ }} is template syntax.
func Render(spec Spec, data Data, now time.Time) (Rendered, error) {
	var out Rendered
	limits := &budget{bytes: MaxRenderedBytes, steps: MaxRenderSteps}
	base, err := expand("path pattern", spec.PathPattern, data, now, limits)
	if err != nil {
		return out, err
	}
	base, err = cleanBase(base)
	if err != nil {
		return out, err
	}
	if utf8.RuneCountInString(base) > MaxTitleLength {
		return out, fmt.Errorf("the path %q is longer than %d characters", base, MaxTitleLength)
	}
	out.BasePath = base

	seen := map[string]bool{}
	for _, f := range spec.Files {
		name, err := expand("file name "+f.Name, f.Name, data, now, limits)
		if err != nil {
			return out, err
		}
		full, err := cleanFile(base, name)
		if err != nil {
			return out, err
		}
		if seen[full] {
			return out, fmt.Errorf("two files render to %s", full)
		}
		seen[full] = true
		content, err := expand(f.Name, f.Content, data, now, limits)
		if err != nil {
			return out, err
		}
		out.Files = append(out.Files, RenderedFile{Path: full, Content: content})
	}

	title := spec.PullRequest.Title
	if strings.TrimSpace(title) == "" {
		title = "Tofy: {{ .Template.Name }} at {{ .Request.ID }}"
	}
	if out.Title, err = expand("PR title", title, data, now, limits); err != nil {
		return out, err
	}
	if utf8.RuneCountInString(out.Title) > MaxTitleLength {
		return out, fmt.Errorf("the PR title is longer than %d characters", MaxTitleLength)
	}
	if out.Body, err = expand("PR body", spec.PullRequest.Body, data, now, limits); err != nil {
		return out, err
	}
	return out, nil
}

// MaxRenderedBytes caps everything one Render writes, so a template such as
// {{ range 2000000000 }}x{{ end }} fails instead of exhausting memory.
const MaxRenderedBytes = 1 << 20

// MaxRenderSteps caps the loop iterations and template calls of one Render, so
// {{ range 2000000000 }}{{ end }} or a recursive {{ template }}, which write
// nothing, fail instead of spinning a CPU.
const MaxRenderSteps = 100_000

// MaxTitleLength is the most the PR title and the base path may hold: their
// columns are varchar(255).
const MaxTitleLength = 255

var (
	ErrTooLarge     = fmt.Errorf("the rendered output exceeds %d KiB", MaxRenderedBytes>>10)
	ErrTooManySteps = fmt.Errorf("the template runs more than %d loop iterations or template calls", MaxRenderSteps)
)

type budget struct {
	bytes int
	steps int
}

type cappedWriter struct {
	buf    bytes.Buffer
	budget *budget
}

func (w *cappedWriter) Write(p []byte) (int, error) {
	if len(p) > w.budget.bytes {
		return 0, ErrTooLarge
	}
	w.budget.bytes -= len(p)
	return w.buf.Write(p)
}

// stepFunc is called at the start of every range iteration and template call.
const stepFunc = "tofyStep"

func expand(name, text string, data Data, now time.Time, b *budget) (string, error) {
	fm := funcs(now)
	fm[stepFunc] = func() (string, error) {
		if b.steps--; b.steps < 0 {
			return "", ErrTooManySteps
		}
		return "", nil
	}
	t, err := template.New(name).Option("missingkey=error").Funcs(fm).Parse(text)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	step, err := template.New(stepFunc).Funcs(fm).Parse("{{ " + stepFunc + " }}")
	if err != nil {
		return "", err
	}
	for _, tt := range t.Templates() {
		if tt.Tree != nil {
			countSteps(tt.Tree.Root, step.Tree.Root.Nodes[0])
			tt.Tree.Root.Nodes = append([]parse.Node{step.Tree.Root.Nodes[0]}, tt.Tree.Root.Nodes...)
		}
	}
	w := &cappedWriter{budget: b}
	if err := t.Execute(w, data); err != nil {
		for _, limit := range []error{ErrTooLarge, ErrTooManySteps} {
			if errors.Is(err, limit) {
				return "", fmt.Errorf("%s: %w", name, limit)
			}
		}
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return w.buf.String(), nil
}

// countSteps puts the step call first in the body of every range under n.
func countSteps(n parse.Node, step parse.Node) {
	switch n := n.(type) {
	case *parse.ListNode:
		if n == nil {
			return
		}
		for _, c := range n.Nodes {
			countSteps(c, step)
		}
	case *parse.IfNode:
		countSteps(n.List, step)
		countSteps(n.ElseList, step)
	case *parse.WithNode:
		countSteps(n.List, step)
		countSteps(n.ElseList, step)
	case *parse.RangeNode:
		countSteps(n.List, step)
		countSteps(n.ElseList, step)
		n.List.Nodes = append([]parse.Node{step}, n.List.Nodes...)
	}
}

func funcs(now time.Time) template.FuncMap {
	return template.FuncMap{
		"lower": strings.ToLower,
		"upper": strings.ToUpper,
		"slug":  Slug,
		"quote": func(v any) string { return strconv.Quote(fmt.Sprint(v)) },
		"default": func(def, v any) any {
			if isBlank(v) {
				return def
			}
			return v
		},
		"join": func(sep string, v any) string {
			switch x := v.(type) {
			case []string:
				return strings.Join(x, sep)
			case []any:
				parts := make([]string, len(x))
				for i, p := range x {
					parts[i] = fmt.Sprint(p)
				}
				return strings.Join(parts, sep)
			}
			return fmt.Sprint(v)
		},
		"now": func() time.Time { return now },
	}
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func Slug(v any) string {
	return strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(fmt.Sprint(v)), "-"), "-")
}

// reservedDirs hold CI workflows that git hosts run on push, before anyone reviews the PR.
var reservedDirs = []string{".github", ".forgejo", ".gitea"}

func cleanBase(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" || strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("path %q must be relative to the repository root", p)
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return "", fmt.Errorf("path %q must not contain ..", p)
		}
	}
	clean := path.Clean(p)
	if clean == "." {
		return "", fmt.Errorf("path %q must name a directory", p)
	}
	first, _, _ := strings.Cut(clean, "/")
	for _, reserved := range reservedDirs {
		if strings.EqualFold(first, reserved) {
			return "", fmt.Errorf("path %q is inside %s, which holds CI configuration", p, reserved)
		}
	}
	return clean + "/", nil
}

func cleanFile(base, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
		return "", fmt.Errorf("file name %q must be a relative path inside %s", name, base)
	}
	return path.Join(base, name), nil
}
