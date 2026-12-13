package templating

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"reflect"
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
	limits := &budget{bytes: MaxRenderedBytes, built: MaxRenderedBytes, steps: MaxRenderSteps}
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
// {{ range 2000000000 }}x{{ end }} fails instead of exhausting memory. It also
// caps, separately, the text its function and method calls build.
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
	ErrTooMuchText  = fmt.Errorf("the template builds more than %d KiB of text", MaxRenderedBytes>>10)
	ErrTooManySteps = fmt.Errorf("the template runs more than %d loop iterations or template calls", MaxRenderSteps)
)

type budget struct {
	bytes int
	built int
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

// chargeFunc is piped after every function or method call that takes arguments,
// so text built into variables counts even though nothing writes it.
const chargeFunc = "tofyCharge"

func expand(name, text string, data Data, now time.Time, b *budget) (string, error) {
	fm := funcs(now, b)
	fm[stepFunc] = func() (string, error) {
		if b.steps--; b.steps < 0 {
			return "", ErrTooManySteps
		}
		return "", nil
	}
	fm[chargeFunc] = func(v any) (any, error) {
		if s, ok := v.(string); ok {
			if b.built -= len(s); b.built < 0 {
				return nil, ErrTooMuchText
			}
		}
		return v, nil
	}
	t, err := template.New(name).Option("missingkey=error").Funcs(fm).Parse(text)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	hooks, err := template.New(stepFunc).Funcs(fm).Parse("{{ " + stepFunc + " }}{{ " + chargeFunc + " }}")
	if err != nil {
		return "", err
	}
	step := hooks.Tree.Root.Nodes[0]
	charge := hooks.Tree.Root.Nodes[1].(*parse.ActionNode).Pipe.Cmds[0]
	for _, tt := range t.Templates() {
		if tt.Tree != nil {
			chargeCalls(tt.Tree.Root, charge)
			countSteps(tt.Tree.Root, step)
			tt.Tree.Root.Nodes = append([]parse.Node{step}, tt.Tree.Root.Nodes...)
		}
	}
	w := &cappedWriter{budget: b}
	if err := t.Execute(w, data); err != nil {
		for _, limit := range []error{ErrTooLarge, ErrTooMuchText, ErrTooManySteps} {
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

// chargeCalls pipes every call with arguments under n into charge. slice and
// index return part of their input, so they build nothing.
func chargeCalls(n parse.Node, charge *parse.CommandNode) {
	switch n := n.(type) {
	case *parse.ListNode:
		if n == nil {
			return
		}
		for _, c := range n.Nodes {
			chargeCalls(c, charge)
		}
	case *parse.ActionNode:
		chargeCalls(n.Pipe, charge)
	case *parse.TemplateNode:
		chargeCalls(n.Pipe, charge)
	case *parse.IfNode:
		chargeBranch(&n.BranchNode, charge)
	case *parse.WithNode:
		chargeBranch(&n.BranchNode, charge)
	case *parse.RangeNode:
		chargeBranch(&n.BranchNode, charge)
	case *parse.ChainNode:
		chargeCalls(n.Node, charge)
	case *parse.PipeNode:
		if n == nil {
			return
		}
		cmds := make([]*parse.CommandNode, 0, 2*len(n.Cmds))
		for i, c := range n.Cmds {
			for _, a := range c.Args {
				chargeCalls(a, charge)
			}
			cmds = append(cmds, c)
			if id, ok := c.Args[0].(*parse.IdentifierNode); ok && (id.Ident == "slice" || id.Ident == "index") {
				continue
			}
			if i > 0 || len(c.Args) > 1 {
				cmds = append(cmds, charge)
			}
		}
		n.Cmds = cmds
	}
}

func chargeBranch(n *parse.BranchNode, charge *parse.CommandNode) {
	chargeCalls(n.Pipe, charge)
	chargeCalls(n.List, charge)
	chargeCalls(n.ElseList, charge)
}

// funcs overrides the builtins that can build more than their input in one
// call, so a single call stops at the budget instead of allocating first.
func funcs(now time.Time, b *budget) template.FuncMap {
	return template.FuncMap{
		"print":    func(args ...any) (string, error) { return sprint(b.built, false, args) },
		"println":  func(args ...any) (string, error) { return sprint(b.built, true, args) },
		"printf":   func(format string, args ...any) (string, error) { return sprintf(b.built, format, args) },
		"html":     escaper(b, template.HTMLEscapeString),
		"js":       escaper(b, template.JSEscapeString),
		"urlquery": escaper(b, url.QueryEscape),
		"lower":    strings.ToLower,
		"upper":    strings.ToUpper,
		"slug":     Slug,
		"quote":    func(v any) string { return strconv.Quote(fmt.Sprint(v)) },
		"default": func(def, v any) any {
			if isBlank(v) {
				return def
			}
			return v
		},
		"join": func(sep string, v any) (string, error) {
			var parts []string
			switch x := v.(type) {
			case []string:
				parts = x
			case []any:
				parts = make([]string, len(x))
				for i, p := range x {
					parts[i] = fmt.Sprint(p)
				}
			default:
				return fmt.Sprint(v), nil
			}
			n := len(sep) * max(len(parts)-1, 0)
			for _, p := range parts {
				n += len(p)
			}
			if n > b.built {
				return "", ErrTooMuchText
			}
			return strings.Join(parts, sep), nil
		},
		"now": func() time.Time { return now },
	}
}

// sprint matches fmt.Sprint and fmt.Sprintln, but stops once the text exceeds left.
func sprint(left int, line bool, args []any) (string, error) {
	var sb strings.Builder
	for i, a := range args {
		if i > 0 && (line || !isString(args[i-1]) && !isString(a)) {
			sb.WriteByte(' ')
		}
		sb.WriteString(fmt.Sprint(a))
		if sb.Len() > left {
			return "", ErrTooMuchText
		}
	}
	if line {
		sb.WriteByte('\n')
	}
	return sb.String(), nil
}

func isString(v any) bool {
	return v != nil && reflect.TypeOf(v).Kind() == reflect.String
}

func sprintf(left int, format string, args []any) (string, error) {
	l := &textLimit{left: left}
	wrapped := make([]any, len(args))
	for i, a := range args {
		wrapped[i] = limitedArg{a, l}
	}
	s := fmt.Sprintf(format, wrapped...)
	return s, l.err
}

type textLimit struct {
	left int
	err  error
}

// limitedArg formats its value only while the limit allows, checking the width
// and precision first because fmt pads before it writes anything.
type limitedArg struct {
	v any
	l *textLimit
}

func (a limitedArg) Format(f fmt.State, verb rune) {
	width, _ := f.Width()
	prec, _ := f.Precision()
	if a.l.err != nil || width > a.l.left || prec > a.l.left {
		a.l.err = ErrTooMuchText
		return
	}
	s := fmt.Sprintf(fmt.FormatString(f, verb), a.v)
	if a.l.left -= len(s); a.l.left < 0 {
		a.l.err = ErrTooMuchText
		return
	}
	io.WriteString(f, s)
}

func escaper(b *budget, escape func(string) string) func(...any) (string, error) {
	return func(args ...any) (string, error) {
		s, err := sprint(b.built, false, args)
		if err != nil {
			return "", err
		}
		return escape(s), nil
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
