package provider_test

import (
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// TestNormalizeStatus pins the normalized status vocabulary (F30): raw Lima
// status strings map onto running/stopped/creating/broken/unknown. Casing and
// surrounding whitespace are tolerated; an unrecognised status degrades to
// "unknown" so a newer Lima cannot break a refresh (raw_status keeps the
// original).
func TestNormalizeStatus(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		raw  string
		want string
	}{
		{"Running", normalizedStatusRunning},
		{"Stopped", normalizedStatusStopped},
		{"Uninitialized", normalizedStatusCreating},
		{"Installing", normalizedStatusCreating},
		{"Broken", normalizedStatusBroken},
		{"", normalizedStatusUnknown},
		// A status Lima has not shipped yet must degrade, not break.
		{"Hibernating", normalizedStatusUnknown},
		// Casing and whitespace must not matter.
		{"running", normalizedStatusRunning},
		{"  Stopped  ", normalizedStatusStopped},
	}

	for _, testCase := range tests {
		t.Run(testCase.raw, func(t *testing.T) {
			t.Parallel()

			if got := limaProvider.NormalizeStatus(testCase.raw); got != testCase.want {
				t.Errorf("NormalizeStatus(%q) = %q, want %q", testCase.raw, got, testCase.want)
			}
		})
	}
}
