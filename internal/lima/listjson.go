package lima

import (
	"context"
	"fmt"

	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// listJSONLines runs a limactl command that prints one JSON object per line
// and decodes every line into T. label names the command in parse-error
// messages. A nil result normalizes to an empty slice.
func (l Controller) listJSONLines[T any](ctx context.Context, label string, args ...string) ([]T, error) {
	out, err := l.Run(ctx, args...)
	if err != nil {
		return nil, err
	}

	items, err := helpers.ParseJSONLines[T](out)
	if err != nil {
		return nil, fmt.Errorf("parse Limactl %s output: %w", label, err)
	}

	if items == nil {
		return []T{}, nil
	}

	return items, nil
}

// findIndexByName returns the index of the first entry whose name matches,
// with nameOf reading the entry's name. The second result reports whether a
// match was found. (Index, not element: the ireturn linter forbids returning
// a bare generic type parameter.)
func findIndexByName[T any](all []T, name string, nameOf func(T) string) (int, bool) {
	for idx, item := range all {
		if nameOf(item) == name {
			return idx, true
		}
	}

	return -1, false
}
