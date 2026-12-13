package templating

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Values validates raw form input against the variable schema. It returns the typed
// values for every declared variable and per-variable error messages.
func Values(vars []Variable, input map[string]any) (map[string]any, map[string]string) {
	out := make(map[string]any, len(vars))
	errs := map[string]string{}
	for _, v := range vars {
		raw, ok := input[v.Name]
		if !ok || isBlank(raw) {
			if v.Default != nil && !isBlank(v.Default) {
				raw, ok = v.Default, true
			} else {
				ok = false
			}
		}
		if !ok {
			if v.Required {
				errs[v.Name] = "This field is required."
			}
			out[v.Name] = zero(v.Type)
			continue
		}
		val, err := Coerce(v, raw)
		if err != nil {
			errs[v.Name] = err.Error()
			out[v.Name] = zero(v.Type)
			continue
		}
		if err := check(v, val); err != nil {
			errs[v.Name] = err.Error()
		}
		out[v.Name] = val
	}
	return out, errs
}

// Coerce converts a raw JSON/form value to the variable's Go type.
func Coerce(v Variable, raw any) (any, error) {
	switch v.Type {
	case String, Enum:
		switch x := raw.(type) {
		case string:
			return strings.TrimSpace(x), nil
		case float64, int, int64, bool:
			return fmt.Sprint(x), nil
		}
		return nil, errors.New("Must be text.")
	case Number:
		var f float64
		switch x := raw.(type) {
		case float64:
			f = x
		case int:
			f = float64(x)
		case int64:
			f = float64(x)
		case string:
			parsed, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
			if err != nil {
				return nil, errors.New("Must be a number.")
			}
			f = parsed
		default:
			return nil, errors.New("Must be a number.")
		}
		if f == math.Trunc(f) && math.Abs(f) < 1<<53 {
			return int64(f), nil
		}
		return f, nil
	case Bool:
		switch x := raw.(type) {
		case bool:
			return x, nil
		case string:
			b, err := strconv.ParseBool(strings.TrimSpace(x))
			if err != nil {
				return nil, errors.New("Must be true or false.")
			}
			return b, nil
		}
		return nil, errors.New("Must be true or false.")
	case List:
		var items []string
		switch x := raw.(type) {
		case []string:
			items = x
		case []any:
			for _, item := range x {
				s, ok := item.(string)
				if !ok {
					s = fmt.Sprint(item)
				}
				items = append(items, s)
			}
		case string:
			items = strings.FieldsFunc(x, func(r rune) bool { return r == ',' || r == '\n' })
		default:
			return nil, errors.New("Must be a list.")
		}
		clean := []string{}
		for _, s := range items {
			if s = strings.TrimSpace(s); s != "" {
				clean = append(clean, s)
			}
		}
		return clean, nil
	}
	return nil, fmt.Errorf("Unknown type %q.", v.Type)
}

func check(v Variable, val any) error {
	rules := v.Validation
	switch x := val.(type) {
	case string:
		if v.Type == Enum && !slices.Contains(rules.AllowedValues, x) {
			return fmt.Errorf("Must be one of: %s.", strings.Join(rules.AllowedValues, ", "))
		}
		if v.Type == String && len(rules.AllowedValues) > 0 && !slices.Contains(rules.AllowedValues, x) {
			return fmt.Errorf("Must be one of: %s.", strings.Join(rules.AllowedValues, ", "))
		}
		if err := matches(rules.Regex, x); err != nil {
			return err
		}
		return bounds(rules, float64(utf8.RuneCountInString(x)), "characters")
	case int64:
		return bounds(rules, float64(x), "")
	case float64:
		return bounds(rules, x, "")
	case []string:
		for _, item := range x {
			if len(rules.AllowedValues) > 0 && !slices.Contains(rules.AllowedValues, item) {
				return fmt.Errorf("%q is not one of: %s.", item, strings.Join(rules.AllowedValues, ", "))
			}
			if err := matches(rules.Regex, item); err != nil {
				return fmt.Errorf("%q: %v", item, err)
			}
		}
		return bounds(rules, float64(len(x)), "items")
	}
	return nil
}

func matches(pattern, s string) error {
	if pattern == "" {
		return nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return fmt.Errorf("The template's regex is invalid: %v", err)
	}
	if !re.MatchString(s) {
		return fmt.Errorf("Must match %s.", pattern)
	}
	return nil
}

func bounds(rules Validation, n float64, unit string) error {
	suffix := ""
	if unit != "" {
		suffix = " " + unit
	}
	if rules.Min != nil && n < *rules.Min {
		return fmt.Errorf("Must be at least %s%s.", trim(*rules.Min), suffix)
	}
	if rules.Max != nil && n > *rules.Max {
		return fmt.Errorf("Must be at most %s%s.", trim(*rules.Max), suffix)
	}
	return nil
}

func trim(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func isBlank(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case []string:
		return len(x) == 0
	}
	return false
}

func zero(t VarType) any {
	switch t {
	case Number:
		return int64(0)
	case Bool:
		return false
	case List:
		return []string{}
	}
	return ""
}
