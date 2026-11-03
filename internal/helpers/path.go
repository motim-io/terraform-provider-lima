package helpers

import (
	"errors"
)

// ErrPathEmpty is returned when a path is empty.
var ErrPathEmpty = errors.New("path must not be empty")

// ErrPathRelative is returned when a path is relative.
var ErrPathRelative = errors.New("must be an absolute path")

// ValidateAbsolutePath validates that path is an absolute path.
// Lima resolves mount locations relative to its own working directory,
// so relative paths are ambiguous. A leading "~" is accepted because
// the provider expands it before use.
func ValidateAbsolutePath(path string) error {
	if path == "" {
		return ErrPathEmpty
	}

	if path[0] == '/' || path[0] == '~' {
		return nil
	}

	return ErrPathRelative
}
