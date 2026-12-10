package helpers

import (
	"reflect"
	"slices"
)

// DeepCopy creates a deep copy of a YAML tree (map[string]any / []any).
func DeepCopy(input any) any {
	switch typed := input.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, val := range typed {
			out[key] = DeepCopy(val)
		}

		return out
	case []any:
		out := make([]any, len(typed))
		for idx, val := range typed {
			out[idx] = DeepCopy(val)
		}

		return out
	default:
		return input
	}
}

// FilterZeroValues removes entries whose value is the zero value for its type.
func FilterZeroValues(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))

	for key, value := range m {
		if !IsZero(value) {
			out[key] = value
		}
	}

	return out
}

// IsZero reports whether a value is the zero value for its type.
// Uses reflect to avoid cyclomatic complexity from switch-case.
// Maps and slices: empty (len == 0) counts as zero.
func IsZero(value any) bool {
	if value == nil {
		return true
	}

	switch val := value.(type) {
	case map[string]any:
		return len(val) == 0
	case []any:
		return len(val) == 0
	}

	rv := reflect.ValueOf(value)

	return rv.IsZero()
}

// SortedMap returns a sorted list of "key=value" strings from a map.
// This ensures deterministic ordering.
func SortedMap(entries map[string]string) []string {
	if len(entries) == 0 {
		return nil
	}

	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	result := make([]string, 0, len(keys))
	for _, k := range keys {
		result = append(result, k+"="+entries[k])
	}

	return result
}
