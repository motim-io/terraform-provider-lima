// Package interfaces provides abstraction interfaces for external libraries.
package interfaces

// Version abstracts hashicorp/go-version for dependency injection.
type Version interface {
	// LessThan reports whether v is less than other.
	LessThan(other Version) bool
	// GreaterThan reports whether v is greater than other.
	GreaterThan(other Version) bool
	// Original returns the original version string.
	Original() string
	// Parse creates a new Version from a semver string.
	Parse(s string) (Version, error)
}
