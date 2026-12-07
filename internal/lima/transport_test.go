package lima_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// createRecordingFakeLimactl creates a fake limactl that appends every
// invocation's arguments (one per line) to a record file. It answers
// --version with "Limactl version <version>" and any other command with
// "list-output". It returns the binary path and the record file path.
func createRecordingFakeLimactl(t *testing.T, tmpDir, version string) (string, string) {
	t.Helper()

	record := filepath.Join(tmpDir, "calls.log")

	script := fmt.Sprintf(
		"printf '%%s\\n' \"$@\" >> %s\n"+
			"if [ \"$1\" = \"--version\" ]; then\n"+
			"\techo \"Limactl version %s\"\n"+
			"\texit 0\n"+
			"fi\n"+
			"echo \"list-output\"\n"+
			"exit 0\n",
		strconv.Quote(record), version)

	return helpers.CreateFakeScriptCommand(t, tmpDir, "limactl", script), record
}

// countRecordedCalls counts how many recorded invocations started with the
// given first argument.
func countRecordedCalls(t *testing.T, record, firstArg string) int {
	t.Helper()

	content, err := os.ReadFile(filepath.Clean(record))
	if err != nil {
		t.Fatalf("failed to read record file %q: %v", record, err)
	}

	count := 0

	for line := range strings.SplitSeq(string(content), "\n") {
		if line == firstArg {
			count++
		}
	}

	return count
}

// ── LocalTransport ───────────────────────────────────────────────────────────

func TestLocalTransportRun(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fake := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListCommand: testListOutput,
	})

	transport := lima.NewLocalTransport(lima.LocalTransportOptions{
		Path:          fake,
		Home:          t.TempDir(),
		Environment:   nil,
		WaitDelay:     30 * time.Second,
		VersionParser: testVersionFactory(),
		MinVersion:    nil,
		MaxVersion:    nil,
	})

	out, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	if out != testListOutput+"\n" {
		t.Errorf("Run output = %q, want %q", out, testListOutput+"\n")
	}
}

func TestLocalTransportRunFailure(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fake := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	transport := lima.NewLocalTransport(lima.LocalTransportOptions{
		Path:          fake,
		Home:          "",
		Environment:   nil,
		WaitDelay:     30 * time.Second,
		VersionParser: testVersionFactory(),
		MinVersion:    nil,
		MaxVersion:    nil,
	})

	_, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err == nil {
		t.Fatal("Run error = nil, want failure")
	}

	if !strings.Contains(err.Error(), "exit status 1") {
		t.Errorf("Run error = %v, want exit status 1", err)
	}
}

func TestLocalTransportBinaryNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	transport := lima.NewLocalTransport(lima.LocalTransportOptions{
		Path:          "definitely-not-a-real-binary-xyz",
		Home:          "",
		Environment:   nil,
		WaitDelay:     30 * time.Second,
		VersionParser: testVersionFactory(),
		MinVersion:    nil,
		MaxVersion:    nil,
	})

	_, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err == nil {
		t.Fatal("Run error = nil, want failure")
	}

	if !strings.Contains(err.Error(), "not found in PATH") {
		t.Errorf("Run error = %v, want 'not found in PATH'", err)
	}
}

func TestLocalTransportWorldWritable(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fake := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListCommand: testListOutput,
	})

	chmodErr := os.Chmod(fake, testWorldWritableFilePerm)
	if chmodErr != nil {
		t.Fatalf("failed to chmod fake: %v", chmodErr)
	}

	transport := lima.NewLocalTransport(lima.LocalTransportOptions{
		Path:          fake,
		Home:          "",
		Environment:   nil,
		WaitDelay:     30 * time.Second,
		VersionParser: testVersionFactory(),
		MinVersion:    nil,
		MaxVersion:    nil,
	})

	_, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if !errors.Is(err, lima.ErrWorldWritableBinary) {
		t.Errorf("Run error = %v, want ErrWorldWritableBinary", err)
	}
}

// ── Lazy version check (first production caller of CheckVersion logic) ──────

func TestControllerVersionCheckOnce(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fake, record := createRecordingFakeLimactl(t, tmpDir, testMinVersion)

	opts := testControllerOptions()
	opts.Path = fake
	opts.Home = t.TempDir()
	opts.WaitDelay = 30 * time.Second
	opts.MinVersion = testParsedMinVersion()
	opts.MaxVersion = mustParseVersion(lima.MaxTestedLimactlVersion)

	controller := lima.NewController(opts)

	out, err := controller.Run(t.Context(), testListCommand)
	if err != nil {
		t.Fatalf("first Run error = %v", err)
	}

	if out != testListOutput+"\n" {
		t.Errorf("first Run output = %q, want %q", out, testListOutput+"\n")
	}

	if got := countRecordedCalls(t, record, testVersionFlag); got != 1 {
		t.Errorf("--version probes after first Run = %d, want 1", got)
	}

	_, err = controller.Run(t.Context(), testListCommand)
	if err != nil {
		t.Fatalf("second Run error = %v", err)
	}

	if got := countRecordedCalls(t, record, testVersionFlag); got != 1 {
		t.Errorf("--version probes after second Run = %d, want 1 (result cached)", got)
	}
}

func TestControllerVersionCheckTooOld(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fake := createFakeLimactl(t, tmpDir, "Limactl version 2.0.0\n")

	opts := testControllerOptions()
	opts.Path = fake
	opts.WaitDelay = 30 * time.Second
	opts.MinVersion = testParsedMinVersion()
	opts.MaxVersion = mustParseVersion(lima.MaxTestedLimactlVersion)

	controller := lima.NewController(opts)

	_, err := controller.Run(t.Context(), testListCommand)
	if err == nil {
		t.Fatal("Run error = nil, want version failure")
	}

	if !errors.Is(err, lima.ErrUnsupportedLimactlVersion) {
		t.Errorf("Run error = %v, want ErrUnsupportedLimactlVersion", err)
	}
}

func TestControllerVersionCheckFailureNotCached(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fake := helpers.CreateStatefulFakeCommand(t, tmpDir, "limactl", []helpers.StatefulCommand{
		{
			Key:            testVersionFlag,
			BeforeOutput:   "",
			BeforeExitCode: 1,
			AfterOutput:    "Limactl version " + testMinVersion,
			AfterExitCode:  0,
			Transitions:    1,
		},
	}, 0)

	opts := testControllerOptions()
	opts.Path = fake
	opts.WaitDelay = 30 * time.Second
	opts.MinVersion = testParsedMinVersion()
	opts.MaxVersion = mustParseVersion(lima.MaxTestedLimactlVersion)

	controller := lima.NewController(opts)

	_, err := controller.Run(t.Context(), testListCommand)
	if err == nil {
		t.Fatal("first Run error = nil, want version failure")
	}

	_, err = controller.Run(t.Context(), testListCommand)
	if err != nil {
		t.Fatalf("second Run error = %v, want success after version recovery", err)
	}
}

func TestControllerVersionCheckUnparsableOutput(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fake := createFakeLimactl(t, tmpDir, "garbage output\n")

	opts := testControllerOptions()
	opts.Path = fake
	opts.WaitDelay = 30 * time.Second
	opts.MinVersion = testParsedMinVersion()
	opts.MaxVersion = mustParseVersion(lima.MaxTestedLimactlVersion)

	controller := lima.NewController(opts)

	_, err := controller.Run(t.Context(), testListCommand)
	if err == nil {
		t.Fatal("Run error = nil, want unparsable version failure")
	}

	if !errors.Is(err, lima.ErrUnrecognizedVersionOutput) {
		t.Errorf("Run error = %v, want ErrUnrecognizedVersionOutput", err)
	}
}

func TestControllerVersionCheckSkippedWithoutVersions(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fake, record := createRecordingFakeLimactl(t, tmpDir, testMinVersion)

	opts := testControllerOptions()
	opts.Path = fake
	opts.WaitDelay = 30 * time.Second
	// MinVersion/MaxVersion stay nil: no version bounds configured.

	controller := lima.NewController(opts)

	_, err := controller.Run(t.Context(), testListCommand)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	if got := countRecordedCalls(t, record, testVersionFlag); got != 0 {
		t.Errorf("--version probes = %d, want 0 (no bounds configured)", got)
	}
}

func TestControllerZeroValueNoVersionCheck(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fake := helpers.CreateFakeCommandWithExit(t, tmpDir, "limactl", map[string]helpers.ExitCommand{
		testVersionFlag: {Output: "", ExitCode: 1},
		testListCommand: {Output: testListOutput, ExitCode: 0},
	}, 0)

	// A zero-value Controller (built by struct literal, as existing unit
	// tests do) has no Transport: it must keep the historical behavior —
	// no version check even with bounds configured.
	client := lima.Controller{
		Path:          fake,
		Home:          t.TempDir(),
		Environment:   nil,
		NamePrefix:    testVMName,
		VersionParser: testVersionFactory(),
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    mustParseVersion(lima.MaxTestedLimactlVersion),
		Transport:     nil,
	}

	out, err := client.Run(t.Context(), testListCommand)
	if err != nil {
		t.Fatalf("Run error = %v, want success (no version check on zero-value Controller)", err)
	}

	if out != testListOutput+"\n" {
		t.Errorf("Run output = %q, want %q", out, testListOutput+"\n")
	}
}
