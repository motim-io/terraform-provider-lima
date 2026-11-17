package helpers

import "fmt"

// Wrap wraps an error with an operation label for consistent error context.
// Returns nil when err is nil.
func Wrap(err error, msg string) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", msg, err)
}
