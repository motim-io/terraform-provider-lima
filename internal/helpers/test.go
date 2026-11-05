package helpers

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeCommandPerm is the file permission for test fake CLI binaries.
const fakeCommandPerm = 0o755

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

// CreateFakeCommand creates a fake CLI binary in tmpDir that responds to
// specified commands with given outputs. Commands is a map of command key
// (space-separated positional arguments) to stdout output. For example,
// "disk list --json" matches limactl disk list --json. Single-word keys
// match against $1. Any unmatched command exits with status 0.
func CreateFakeCommand(t *testing.T, tmpDir, binaryName string, commands map[string]string) string {
	t.Helper()

	binary := filepath.Join(tmpDir, binaryName)

	var scriptBuilder strings.Builder

	fmt.Fprintf(&scriptBuilder, "#!/bin/sh\n")

	for cmd, output := range commands {
		escaped := strings.ReplaceAll(output, `"`, `\"`)
		parts := strings.Fields(cmd)

		var conditions strings.Builder

		for idx, part := range parts {
			if idx > 0 {
				fmt.Fprintf(&conditions, " ] && [ ")
			}

			fmt.Fprintf(&conditions, "$%d = \"%s\"", idx+1, part)
		}

		fmt.Fprintf(&scriptBuilder,
			"if [ %s ]; then\n\techo \"%s\"\n\texit 0\nfi\n",
			conditions.String(),
			escaped,
		)
	}

	fmt.Fprintf(&scriptBuilder, "	exit 0\n")

	writeErr := os.WriteFile(binary, []byte(scriptBuilder.String()), fakeCommandPerm)
	if writeErr != nil {
		t.Fatalf("failed to create fake command %q: %v", binaryName, writeErr)
	}

	return binary
}

// CreateFailingCommand creates a fake CLI binary in tmpDir that always exits
// with status 1 regardless of the command.
func CreateFailingCommand(t *testing.T, tmpDir, binaryName string) string {
	t.Helper()

	binary := filepath.Join(tmpDir, binaryName)
	script := "#!/bin/sh\nexit 1\n"

	writeErr := os.WriteFile(binary, []byte(script), fakeCommandPerm)
	if writeErr != nil {
		t.Fatalf("failed to create failing command %q: %v", binaryName, writeErr)
	}

	return binary
}
