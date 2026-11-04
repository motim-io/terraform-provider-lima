// Package abi provides abstraction implementations for external libraries.
package abi

import (
	"github.com/hashicorp/go-version"
)

// GoVersion wraps hashicorp/go-version.Version with typed comparison methods.
type GoVersion struct {
	v *version.Version
}

// NewGoVersion creates a GoVersion from a parsed version.
func NewGoVersion(v *version.Version) GoVersion {
	return GoVersion{v: v}
}

// LessThan reports whether v is less than other.
func (g GoVersion) LessThan(other GoVersion) bool {
	return g.v.LessThan(other.v)
}

// GreaterThan reports whether v is greater than other.
func (g GoVersion) GreaterThan(other GoVersion) bool {
	return g.v.GreaterThan(other.v)
}

// Original returns the original version string.
func (g GoVersion) Original() string {
	return g.v.Original()
}
