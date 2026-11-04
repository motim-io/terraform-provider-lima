package helpers

import (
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
// specified commands with given outputs. Commands is a map of first-argument
// (subcommand) to stdout output. Any unmatched command exits with status 0.
func CreateFakeCommand(t *testing.T, tmpDir, binaryName string, commands map[string]string) string {
	t.Helper()

	binary := filepath.Join(tmpDir, binaryName)

	var scriptBuilder strings.Builder
	scriptBuilder.WriteString("#!/bin/sh\n")

	for cmd, output := range commands {
		scriptBuilder.WriteString("if [ \"$1\" = \"" + cmd + "\" ]; then\n")
		scriptBuilder.WriteString("\techo \"" + strings.ReplaceAll(output, `"`, `\"`) + "\"\n")
		scriptBuilder.WriteString("\texit 0\n")
		scriptBuilder.WriteString("fi\n")
	}

	scriptBuilder.WriteString("	exit 0\n")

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
