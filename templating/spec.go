package templating

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"app/expiry"
)

type VarType string

const (
	String VarType = "string"
	Number VarType = "number"
	Bool   VarType = "bool"
	Enum   VarType = "enum"
	List   VarType = "list"
)

// Variable describes one form field. A future data-source-backed type would add an
// options source here and resolve it into AllowedValues before rendering the form.
type Variable struct {
	Name       string     `json:"name"`
	Label      string     `json:"label"`
	Help       string     `json:"help,omitempty"`
	Type       VarType    `json:"type"`
	Default    any        `json:"default,omitempty"`
	Required   bool       `json:"required,omitempty"`
	Validation Validation `json:"validation,omitzero"`
}

// Validation bounds a variable. Min/Max apply to the value of a number, the length of
// a string and the item count of a list. AllowedValues are the choices of an enum.
type Validation struct {
	Regex         string   `json:"regex,omitempty"`
	Min           *float64 `json:"min,omitempty"`
	Max           *float64 `json:"max,omitempty"`
	AllowedValues []string `json:"allowed_values,omitempty"`
}

type File struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

type Target struct {
	ConnectionID int64  `json:"connection_id"`
	Repo         string `json:"repo"`
	BaseBranch   string `json:"base_branch"`
}

type PullRequest struct {
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	Reviewers []string `json:"reviewers,omitempty"`
	Labels    []string `json:"labels,omitempty"`
}

// Spec is everything one template version holds besides its identity.
type Spec struct {
	Description   string        `json:"description"`
	AllowedGroups []string      `json:"allowed_groups"`
	Target        Target        `json:"target"`
	PathPattern   string        `json:"path_pattern"`
	Files         []File        `json:"files"`
	Variables     []Variable    `json:"variables"`
	PullRequest   PullRequest   `json:"pull_request"`
	Expiry        expiry.Policy `json:"expiry"`
	SlackChannel  string        `json:"slack_channel,omitempty"`
}

var namePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Check reports structural problems keyed by a dotted field path, for form errors.
func (s Spec) Check() map[string]string {
	errs := map[string]string{}
	if s.Target.Repo == "" || strings.Count(s.Target.Repo, "/") != 1 {
		errs["spec.target.repo"] = "Use the owner/name form."
	}
	if s.Target.BaseBranch == "" {
		errs["spec.target.base_branch"] = "The base branch is required."
	}
	if s.Target.ConnectionID == 0 {
		errs["spec.target.connection_id"] = "Pick a git connection."
	}
	if strings.TrimSpace(s.PathPattern) == "" {
		errs["spec.path_pattern"] = "The path pattern is required."
	} else if dir := reservedPrefix(s.PathPattern); dir != "" {
		errs["spec.path_pattern"] = fmt.Sprintf("Files cannot go inside %s, which holds CI configuration.", dir)
	}
	if len(s.Files) == 0 {
		errs["spec.files"] = "Add at least one file."
	}
	seen := map[string]bool{}
	for i, f := range s.Files {
		if strings.TrimSpace(f.Name) == "" {
			errs[fmt.Sprintf("spec.files.%d.name", i)] = "The file name is required."
		} else if seen[f.Name] {
			errs[fmt.Sprintf("spec.files.%d.name", i)] = "File names must be unique."
		}
		seen[f.Name] = true
	}
	names := map[string]bool{}
	for i, v := range s.Variables {
		key := fmt.Sprintf("spec.variables.%d", i)
		if !namePattern.MatchString(v.Name) {
			errs[key+".name"] = "Use letters, digits and underscores, starting with a letter."
		} else if names[v.Name] {
			errs[key+".name"] = "Variable names must be unique."
		}
		names[v.Name] = true
		if err := checkVariable(v); err != nil {
			errs[key+".type"] = err.Error()
		}
	}
	if err := s.Expiry.Validate(); err != nil {
		errs["spec.expiry"] = err.Error()
	}
	return errs
}

// reservedPrefix catches a literal reserved first directory at save time; Render
// checks the rendered path, whatever the placeholders expand to.
func reservedPrefix(pattern string) string {
	literal, _, _ := strings.Cut(strings.TrimSpace(pattern), "{{")
	first, _, complete := strings.Cut(strings.TrimPrefix(literal, "./"), "/")
	if !complete {
		return ""
	}
	for _, reserved := range reservedDirs {
		if strings.EqualFold(first, reserved) {
			return reserved
		}
	}
	return ""
}

func checkVariable(v Variable) error {
	switch v.Type {
	case String, Number, Bool, List:
	case Enum:
		if len(v.Validation.AllowedValues) == 0 {
			return errors.New("An enum needs allowed values.")
		}
	default:
		return fmt.Errorf("Unknown type %q.", v.Type)
	}
	if v.Validation.Regex != "" {
		if _, err := regexp.Compile(v.Validation.Regex); err != nil {
			return fmt.Errorf("Invalid regex: %v", err)
		}
	}
	if v.Default != nil {
		if _, err := Coerce(v, v.Default); err != nil {
			return fmt.Errorf("Invalid default: %v", err)
		}
	}
	return nil
}
