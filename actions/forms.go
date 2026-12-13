package actions

import (
	"maps"
	"slices"

	"go.laravel.com/validation"
)

// Invalid turns field errors into Laravel's validation errors, in a stable order.
func Invalid(errs map[string]string) validation.Errors {
	var out validation.Errors
	for _, k := range slices.Sorted(maps.Keys(errs)) {
		out.Add(k, errs[k])
	}
	return out
}
