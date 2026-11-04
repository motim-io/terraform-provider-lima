// Package abi provides abstraction implementations for external libraries.
package abi

import (
	"github.com/hashicorp/go-version"
	"github.com/motim/terraform-provider-lima/internal/abi/interfaces"
)

// GoVersion wraps hashicorp/go-version.Version with typed comparison methods.
//
//exhaustruct:optional
type GoVersion struct {
	v *version.Version
}

// NewGoVersion creates a GoVersion from a parsed version.
func NewGoVersion(v *version.Version) GoVersion {
	return GoVersion{v: v}
}

// LessThan reports whether v is less than other.
func (g GoVersion) LessThan(other interfaces.Version) bool {
	otherGo, ok := other.(GoVersion)
	if !ok {
		return false
	}

	return g.v.LessThan(otherGo.v)
}

// GreaterThan reports whether v is greater than other.
func (g GoVersion) GreaterThan(other interfaces.Version) bool {
	otherGo, ok := other.(GoVersion)
	if !ok {
		return false
	}

	return g.v.GreaterThan(otherGo.v)
}

// Original returns the original version string.
func (g GoVersion) Original() string {
	return g.v.Original()
}

var _ interfaces.Version = GoVersion{}
