package helpers

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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

// CreateFakeCommandWithExit creates a fake CLI binary that exits with the
// specified exit code for matching commands. For unmatched commands, it
// exits with the defaultExitCode (typically 0).
func CreateFakeCommandWithExit(t *testing.T, tmpDir, binaryName string,
	commands map[string]ExitCommand, defaultExitCode int,
) string {
	t.Helper()

	binary := filepath.Join(tmpDir, binaryName)

	var scriptBuilder strings.Builder

	fmt.Fprintf(&scriptBuilder, "#!/bin/sh\n")

	for cmd, exitCmd := range commands {
		escaped := strings.ReplaceAll(exitCmd.Output, `"`, `\"`)
		parts := strings.Fields(cmd)

		var conditions strings.Builder

		for idx, part := range parts {
			if idx > 0 {
				fmt.Fprintf(&conditions, " ] && [ ")
			}

			fmt.Fprintf(&conditions, "$%d = \"%s\"", idx+1, part)
		}

		fmt.Fprintf(&scriptBuilder,
			"if [ %s ]; then\n\techo \"%s\"\n\texit %d\nfi\n",
			conditions.String(),
			escaped,
			exitCmd.ExitCode,
		)
	}

	fmt.Fprintf(&scriptBuilder, "\texit %d\n", defaultExitCode)

	writeErr := os.WriteFile(binary, []byte(scriptBuilder.String()), fakeCommandPerm)
	if writeErr != nil {
		t.Fatalf("failed to create fake command %q: %v", binaryName, writeErr)
	}

	return binary
}

// ExitCommand holds the output and exit code for a fake command.
type ExitCommand struct {
	Output   string
	ExitCode int
}

// TestFnName returns the type name of a value for test error messages.
func TestFnName(v any) string {
	return fmt.Sprintf("%T", v)
}

// TestHostInfoJSON builds a HostInfo JSON string for tests.
func TestHostInfoJSON(version, limaHome string, vmTypes []string,
	hostOS, hostArch string, images map[string]string,
) string {
	var builder strings.Builder

	fmt.Fprintf(&builder, `{"version":%s,"limaHome":%s,"vmTypes":%s,"hostOs":%s,"hostArch":%s,"templates":[`,
		strconv.Quote(version),
		strconv.Quote(limaHome),
		TestMarshalStringSlice(vmTypes),
		strconv.Quote(hostOS),
		strconv.Quote(hostArch),
	)

	for name, img := range images {
		fmt.Fprintf(&builder, `{"name":%s,"location":%s}`,
			strconv.Quote(name),
			strconv.Quote(img),
		)

		break
	}

	builder.WriteString(`]}`)

	return builder.String()
}

// TestMarshalStringSlice builds a JSON array of quoted strings.
func TestMarshalStringSlice(s []string) string {
	var builder strings.Builder

	builder.WriteString("[")

	for i, v := range s {
		if i > 0 {
			builder.WriteString(",")
		}

		builder.WriteString(strconv.Quote(v))
	}

	builder.WriteString("]")

	return builder.String()
}
