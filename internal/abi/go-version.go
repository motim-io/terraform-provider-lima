// Package abi provides abstraction implementations for external libraries.
package abi

import (
	"fmt"

	"github.com/hashicorp/go-version"
	"github.com/motim/terraform-provider-lima/internal/abi/interfaces"
)

// GoVersion wraps hashicorp/go-version.Version with typed comparison methods.
type GoVersion struct {
	parser *version.Version
}

// LessThan reports whether v is less than other.
func (g GoVersion) LessThan(other interfaces.Version) bool {
	otherGo, ok := other.(GoVersion)
	if !ok {
		return false
	}

	return g.parser.LessThan(otherGo.parser)
}

// GreaterThan reports whether v is greater than other.
func (g GoVersion) GreaterThan(other interfaces.Version) bool {
	otherGo, ok := other.(GoVersion)
	if !ok {
		return false
	}

	return g.parser.GreaterThan(otherGo.parser)
}

// Original returns the original version string.
func (g GoVersion) Original() string {
	return g.parser.Original()
}

// Parse creates a new Version from a semver string.
func (GoVersion) Parse(s string) (GoVersion, error) {
	v, err := version.NewVersion(s)
	if err != nil {
		return GoVersion{parser: nil}, fmt.Errorf("parse version %q: %w", s, err)
	}

	return GoVersion{parser: v}, nil
}

var _ interfaces.Version = GoVersion{parser: nil}

// VersionFactory creates GoVersion instances from semver strings.
type VersionFactory struct{ GoVersion }

// Parse creates a new GoVersion from a semver string.
func (f VersionFactory) Parse(s string) (GoVersion, error) { return f.GoVersion.Parse(s) }
