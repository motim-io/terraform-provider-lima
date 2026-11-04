package helpers

import (
	"os"
	"strings"
	"testing"
)

// TestTarget returns the test execution target based on TF_TEST_TARGET env var.
// Returns "unit", "acc", or "" (empty = run all).
func TestTarget(t *testing.T) string {
	t.Helper()

	val := os.Getenv("TF_TEST_TARGET")

	val = strings.ToLower(strings.TrimSpace(val))
	if val != "unit" && val != "acc" {
		return ""
	}

	return val
}

// SkipTestUnit skips the test if TF_TEST_TARGET=acc.
func SkipTestUnit(t *testing.T) {
	t.Helper()

	if TestTarget(t) == "acc" {
		t.Skip("skipping unit test (TF_TEST_TARGET=acc)")
	}
}

// SkipTestAcc skips the test if TF_TEST_TARGET=unit.
func SkipTestAcc(t *testing.T) {
	t.Helper()

	if TestTarget(t) == "unit" {
		t.Skip("skipping acceptance test (TF_TEST_TARGET=unit)")
	}
}
