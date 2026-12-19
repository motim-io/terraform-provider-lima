package helpers

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeCommandPerm is the file permission for test fake CLI binaries:
// read+execute only — a fake CLI never needs write (least privilege).
// gosec's G306 requires the mode to be a bit-subset of 0o600, so every
// executable mode (0o500 included) is flagged; the single write site in
// writeFakeCommand carries a documented #nosec G306 exclusion.
const fakeCommandPerm = 0o500

// fakeDataPerm is the file permission for test fake data files.
const fakeDataPerm = 0o600

// fakeCommandSettle is the pause inserted after writing a fake command
// binary on Linux. The kernel keeps a short settling window (empirically
// ~100us-1ms) between the last write to a file and the first exec of it:
// exec'ing inside the window fails with ETXTBSY ("text file busy").
// rename/fsync/stat do not close the window; a 1ms sleep does (validated:
// zero occurrences of the flake with this settle in place).
const fakeCommandSettle = 1 * time.Millisecond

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

// shellConditions builds the shell condition that matches a command's
// positional arguments, e.g. [ $1 = "disk" ] && [ $2 = "list" ].
func shellConditions(parts []string) string {
	var conditions strings.Builder

	for idx, part := range parts {
		if idx > 0 {
			fmt.Fprintf(&conditions, " ] && [ ")
		}

		fmt.Fprintf(&conditions, "$%d = \"%s\"", idx+1, part)
	}

	return conditions.String()
}

// writeFakeCommand writes a fake CLI script to binary with fakeCommandPerm,
// failing the test when the write fails. On Linux it then pauses for
// fakeCommandSettle so the test's first exec of the binary cannot race the
// kernel's write-to-exec settling window (ETXTBSY). failDesc names the fake
// in the failure message (e.g. "failing command").
func writeFakeCommand(t *testing.T, binary, script, failDesc string) {
	t.Helper()

	// Intentional executable perm: a fake CLI must be executable to be exec'd
	// by the code under test, and gosec's file-permission rules require the
	// mode to be a bit-subset of 0o600 — so every executable mode (0o500
	// included) is flagged. 0o500 (r-x) is the least-privilege mode that
	// works; gosec's rule targets production code, not test fakes.
	writeErr := os.WriteFile(binary, []byte(script), fakeCommandPerm) // #nosec G306
	if writeErr != nil {
		// coverage: t.Fatalf in this helper cannot be reached — writing to a
		// freshly created tmpDir test always succeeds, and failing the test
		// itself would make the branch unverifiable.
		t.Fatalf("failed to create %s %q: %v", failDesc, binary, writeErr)
	}

	// On Linux, exec'ing a freshly written file races the kernel's settling
	// window between the last write and the first exec: exec'ing too soon
	// fails with ETXTBSY ("text file busy"). See fakeCommandSettle.
	if runtime.GOOS == "linux" {
		time.Sleep(fakeCommandSettle)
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

		fmt.Fprintf(&scriptBuilder,
			"if [ %s ]; then\n\techo \"%s\"\n\texit 0\nfi\n",
			shellConditions(parts),
			escaped,
		)
	}

	fmt.Fprintf(&scriptBuilder, "	exit 0\n")

	writeFakeCommand(t, binary, scriptBuilder.String(), "fake command")

	return binary
}

// CreateFailingCommand creates a fake CLI binary in tmpDir that always exits
// with status 1 regardless of the command.
func CreateFailingCommand(t *testing.T, tmpDir, binaryName string) string {
	t.Helper()

	binary := filepath.Join(tmpDir, binaryName)
	script := "#!/bin/sh\nexit 1\n"

	writeFakeCommand(t, binary, script, "failing command")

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

		fmt.Fprintf(&scriptBuilder,
			"if [ %s ]; then\n\techo \"%s\"\n\texit %d\nfi\n",
			shellConditions(parts),
			escaped,
			exitCmd.ExitCode,
		)
	}

	fmt.Fprintf(&scriptBuilder, "\texit %d\n", defaultExitCode)

	writeFakeCommand(t, binary, scriptBuilder.String(), "fake command")

	return binary
}

// ExitCommand holds the output and exit code for a fake command.
type ExitCommand struct {
	Output   string
	ExitCode int
}

// CreateFakeScriptCommand creates a fake CLI binary in tmpDir from a raw
// shell script. Use it when positional-argument matching or stdout-only
// output is not enough: recording argv, writing stderr, or controlling
// exit codes per invocation. The shebang is prepended when missing.
func CreateFakeScriptCommand(t *testing.T, tmpDir, binaryName, script string) string {
	t.Helper()

	binary := filepath.Join(tmpDir, binaryName)

	if !strings.HasPrefix(script, "#!") {
		script = "#!/bin/sh\n" + script
	}

	writeFakeCommand(t, binary, script, "fake script command")

	return binary
}

// StatefulCommand defines a command that changes behavior after a number of calls.
// BeforeTransitions calls return the Before output/exit code. After that, the
// After output/exit code is returned. The command key must match the full command
// arguments (e.g., "disk list --json").
type StatefulCommand struct {
	Key            string
	BeforeOutput   string
	BeforeExitCode int
	AfterOutput    string
	AfterExitCode  int
	Transitions    int // number of calls before switching to After (minimum 1)
}

// CreateStatefulFakeCommand creates a fake CLI binary that changes output after
// a command is called Transitions times. The first Transitions calls return
// BeforeOutput/BeforeExitCode, subsequent calls return AfterOutput/AfterExitCode.
// Uses a file-based counter to persist state across process invocations.
func CreateStatefulFakeCommand(t *testing.T, tmpDir, binaryName string,
	statefulCmds []StatefulCommand, defaultExitCode int,
) string {
	t.Helper()

	binary := filepath.Join(tmpDir, binaryName)
	counterFile := filepath.Join(tmpDir, ".counter")

	scriptBuilder := buildStatefulScript(statefulCmds, defaultExitCode, counterFile)

	writeFakeCommand(t, binary, scriptBuilder, "stateful fake command")

	// Initialize counter file. The counter is a separate data file (not the
	// exec'd script), so it does not need the Linux write-to-exec settle.
	writeErr := os.WriteFile(counterFile, []byte("0"), fakeDataPerm)
	if writeErr != nil {
		// coverage: same t.Fatalf-in-helper rationale as CreateFakeCommand.
		t.Fatalf("failed to create counter file: %v", writeErr)
	}

	return binary
}

func buildStatefulScript(statefulCmds []StatefulCommand, defaultExitCode int,
	counterFile string,
) string {
	var scriptBuilder strings.Builder

	fmt.Fprintf(&scriptBuilder, "#!/bin/sh\n")
	fmt.Fprintf(&scriptBuilder, "counter_file=\"%s\"\n", counterFile)
	fmt.Fprintf(&scriptBuilder, "if [ -f \"$counter_file\" ]; then\n")
	fmt.Fprintf(&scriptBuilder, "\teval counter=$(cat \"$counter_file\")\n")
	fmt.Fprintf(&scriptBuilder, "else\n")
	fmt.Fprintf(&scriptBuilder, "\tcounter=0\n")
	fmt.Fprintf(&scriptBuilder, "fi\n")

	for _, scmd := range statefulCmds {
		scriptBuilder.WriteString(buildStatefulCase(scmd))
	}

	fmt.Fprintf(&scriptBuilder, "exit %d\n", defaultExitCode)

	return scriptBuilder.String()
}

func buildStatefulCase(scmd StatefulCommand) string {
	parts := strings.Fields(scmd.Key)

	// Escape outputs for shell
	beforeEscaped := strings.ReplaceAll(scmd.BeforeOutput, `"`, `\"`)
	afterEscaped := strings.ReplaceAll(scmd.AfterOutput, `"`, `\"`)

	var caseBuilder strings.Builder

	fmt.Fprintf(&caseBuilder,
		"if [ %s ]; then\n",
		shellConditions(parts),
	)
	fmt.Fprintf(&caseBuilder,
		"\tcounter=$((counter+1))\n")
	fmt.Fprintf(&caseBuilder,
		"\techo $counter > \"$counter_file\"\n")
	fmt.Fprintf(&caseBuilder,
		"\tif [ $counter -le %d ]; then\n",
		scmd.Transitions,
	)
	fmt.Fprintf(&caseBuilder,
		"\techo \"%s\"\n\texit %d\n",
		beforeEscaped, scmd.BeforeExitCode,
	)
	fmt.Fprintf(&caseBuilder,
		"\telse\n")
	fmt.Fprintf(&caseBuilder,
		"\techo \"%s\"\n\texit %d\n",
		afterEscaped, scmd.AfterExitCode,
	)
	fmt.Fprintf(&caseBuilder,
		"\tfi\n")
	fmt.Fprintf(&caseBuilder,
		"fi\n")

	return caseBuilder.String()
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

	// Sort the keys so the emitted template is deterministic: map iteration
	// order is random, and only the first entry is emitted below.
	names := make([]string, 0, len(images))
	for name := range images {
		names = append(names, name)
	}

	slices.Sort(names)

	for _, name := range names {
		fmt.Fprintf(&builder, `{"name":%s,"location":%s}`,
			strconv.Quote(name),
			strconv.Quote(images[name]),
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
