package helpers

import (
	"errors"
	"fmt"
	"regexp"
)

// Identifier errors.
var (
	errIdentifierEmpty        = errors.New("identifier must not be empty")
	errIdentifierTooLong      = errors.New("identifier exceeds maximum length of 76 characters")
	errIdentifierInvalidChars = errors.New("identifier must be alphanumeric with optional '.', '-', or '_' separators")
)

// maxIdentifierLength is the maximum length for a Lima identifier.
const maxIdentifierLength = 76

// identifierRe validates Lima identifiers: alphanumeric with limited separators.
// Based on Lima's pkg/identifiers/validate.go (from containerd).
var identifierRe = regexp.MustCompile(`^[A-Za-z0-9]+(?:[._-][A-Za-z0-9]+)*$`)

// ValidateIdentifier validates that identifier is a valid Lima identifier.
// Identifiers must be non-empty, <= 76 chars, and alphanumeric with limited separators.
func ValidateIdentifier(identifier string) error {
	if identifier == "" {
		return errIdentifierEmpty
	}

	if len(identifier) > maxIdentifierLength {
		return fmt.Errorf("%w: %q", errIdentifierTooLong, identifier)
	}

	if !identifierRe.MatchString(identifier) {
		return fmt.Errorf("%w: %q", errIdentifierInvalidChars, identifier)
	}

	return nil
}
