package helpers

import (
	"os"
	"strings"
	"testing"
)

// TestTarget returns the test execution target based on TF_TEST_TARGET env var.
// Returns "unit", "acc", or "" (empty = run all).
func TestTarget() string {
	val := os.Getenv("TF_TEST_TARGET")
	val = strings.ToLower(strings.TrimSpace(val))
	if val != "unit" && val != "acc" {
		return ""
	}
	return val
}

// SkipTestUnit skips the test if TF_TEST_TARGET=acc.
func SkipTestUnit(t *testing.T) {
	if TestTarget() == "acc" {
		t.Skip("skipping unit test (TF_TEST_TARGET=acc)")
	}
}

// SkipTestAcc skips the test if TF_TEST_TARGET=unit.
func SkipTestAcc(t *testing.T) {
	if TestTarget() == "unit" {
		t.Skip("skipping acceptance test (TF_TEST_TARGET=unit)")
	}
}
