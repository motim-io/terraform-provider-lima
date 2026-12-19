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
		Path:        fake,
		Home:        t.TempDir(),
		Environment: nil,
		WaitDelay:   30 * time.Second,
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
		Path:        fake,
		Home:        "",
		Environment: nil,
		WaitDelay:   30 * time.Second,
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
		Path:        testMissingBinary,
		Home:        "",
		Environment: nil,
		WaitDelay:   30 * time.Second,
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

	// Intentional world-writable perm: this test verifies that the local
	// transport rejects world-writable binaries (ErrWorldWritableBinary). The
	// perm is the test's subject, and gosec's file-permission rule targets
	// production code.
	chmodErr := os.Chmod(fake, testWorldWritableFilePerm) // #nosec G302
	if chmodErr != nil {
		t.Fatalf("failed to chmod fake: %v", chmodErr)
	}

	transport := lima.NewLocalTransport(lima.LocalTransportOptions{
		Path:        fake,
		Home:        "",
		Environment: nil,
		WaitDelay:   30 * time.Second,
	})

	_, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if !errors.Is(err, lima.ErrWorldWritableBinary) {
		t.Errorf("Run error = %v, want ErrWorldWritableBinary", err)
	}
}

// runFakeLimaHomeEcho runs a fake limactl that echoes $LIMA_HOME through a
// LocalTransport configured with the given Home/Environment, returning the
// trimmed stdout.
func runFakeLimaHomeEcho(t *testing.T, tmpDir, home string, environment map[string]string) string {
	t.Helper()

	fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl", "echo \"$LIMA_HOME\"\n")

	transport := lima.NewLocalTransport(lima.LocalTransportOptions{
		Path:        fake,
		Home:        home,
		Environment: environment,
		WaitDelay:   30 * time.Second,
	})

	out, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	return strings.TrimSpace(out)
}

// TestLocalTransportRun_ExplicitEnvWinsOverInherited verifies the env
// precedence contract: explicit LIMA_HOME attribute > Environment map >
// inherited environment. os/exec keeps the last value for duplicate keys, so
// the explicit entries must be appended after os.Environ().
func TestLocalTransportRun_ExplicitEnvWinsOverInherited(t *testing.T) {
	helpers.SkipTestUnit(t)
	// Not parallel: uses t.Setenv.

	tests := []struct {
		name        string
		home        string
		environment map[string]string
		want        string
	}{
		{
			name:        "explicit home attribute wins over inherited",
			home:        testExplicitHome,
			environment: nil,
			want:        testExplicitHome,
		},
		{
			name:        "environment map wins over inherited",
			home:        "",
			environment: map[string]string{"LIMA_HOME": testMapHome},
			want:        testMapHome,
		},
		{
			name:        "explicit home attribute wins over environment map",
			home:        testExplicitHome,
			environment: map[string]string{"LIMA_HOME": testMapHome},
			want:        testExplicitHome,
		},
		{
			name:        "inherited home passes through without explicit entries",
			home:        "",
			environment: nil,
			want:        "/inherited",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv("LIMA_HOME", "/inherited")

			got := runFakeLimaHomeEcho(t, t.TempDir(), testCase.home, testCase.environment)
			if got != testCase.want {
				t.Errorf("Run output = %q, want %q", got, testCase.want)
			}
		})
	}
}

// TestLocalTransportRun_EnvironmentVarEcho carries the payload of the provider
// `environment` attribute through the transport: an arbitrary Environment map
// key (not just LIMA_HOME) overrides a differently-valued inherited variable.
// The provider attribute is merged into every limactl invocation, so this is
// the behavior the attribute relies on (see the C1 precedence fix).
func TestLocalTransportRun_EnvironmentVarEcho(t *testing.T) {
	helpers.SkipTestUnit(t)
	// Not parallel: uses t.Setenv.

	t.Setenv(testEnvKey, "inherited")

	fake := helpers.CreateFakeScriptCommand(t, t.TempDir(), "limactl", "echo \"$FOO\"\n")

	transport := lima.NewLocalTransport(lima.LocalTransportOptions{
		Path:        fake,
		Home:        "",
		Environment: map[string]string{testEnvKey: testEnvValue},
		WaitDelay:   30 * time.Second,
	})

	out, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	if echoed := strings.TrimSpace(out); echoed != testEnvValue {
		t.Errorf("Run output = %q, want %q (environment map must win over inherited)", echoed, testEnvValue)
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
