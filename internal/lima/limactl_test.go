package lima_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// testWorldWritableSymlinkPerm is the permission used for the intentionally
// world-writable symlink created to verify VerifyBinarySafe error handling.
const testWorldWritableSymlinkPerm = 0o777

// testWorldWritableFilePerm is the permission used for the intentionally
// world-writable file created to verify VerifyBinarySafe error handling.
const testWorldWritableFilePerm = 0o666

// ── ParseVersionOutput ───────────────────────────────────────────────────────

// parseVersionOutputTests defines test cases for ParseVersionOutput.
func parseVersionOutputTests() []struct {
	name    string
	input   string
	wantErr bool
} {
	return []struct {
		name    string
		input   string
		wantErr bool
	}{
		{
			name:    "valid output",
			input:   "limactl version 2.2.1\n",
			wantErr: false,
		},
		{
			name:    "valid output no newline",
			input:   "limactl version 2.2.1",
			wantErr: false,
		},
		{
			name:    "case insensitive",
			input:   "Limactl Version 2.2.1\n",
			wantErr: false,
		},
		{
			name:    "empty string",
			input:   "",
			wantErr: true,
		},
		{
			name:    "missing version word",
			input:   "limactl 2.2.1\n",
			wantErr: true,
		},
		{
			name:    "missing limactl word",
			input:   "version 2.2.1\n",
			wantErr: true,
		},
		{
			name:    "only one field",
			input:   "limactl\n",
			wantErr: true,
		},
		{
			name:    "garbage output",
			input:   "this is not limactl output\n",
			wantErr: true,
		},
		{
			name:    "invalid version number",
			input:   "limactl version not-a-version\n",
			wantErr: true,
		},
	}
}

func TestParseVersionOutput(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, testCase := range parseVersionOutputTests() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := lima.ParseVersionOutputFunc(testVersionFactory(), testCase.input)
			if (err != nil) != testCase.wantErr {
				t.Errorf("ParseVersionOutput() error = %v, wantErr %v", err, testCase.wantErr)
			}
		})
	}
}

// ── VerifyBinarySafe ─────────────────────────────────────────────────────────

func TestVerifyBinarySafe(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	paths := setupVerifyBinarySafe(t)

	tests := []struct {
		name       string
		path       string
		wantErr    bool
		errType    string // "not found", "symlink", "world-writable"
		wantTarget string // expected resolved path (for symlink test)
	}{
		{
			name:       "non-existent file",
			path:       filepath.Join(paths.tmpDir, "does-not-exist"),
			wantErr:    true,
			errType:    "not found",
			wantTarget: "",
		},
		{
			name:       "regular file safe",
			path:       paths.regular,
			wantErr:    false,
			errType:    "",
			wantTarget: "",
		},
		{
			name:       "world-writable file",
			path:       paths.worldWritable,
			wantErr:    true,
			errType:    "world-writable",
			wantTarget: "",
		},
		{
			name:       "symlink resolved",
			path:       paths.symlink,
			wantErr:    false,
			errType:    "",
			wantTarget: paths.regular,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resolvedPath, err := lima.VerifyBinarySafeFunc(testCase.path)
			if !testCase.wantErr {
				if err != nil {
					t.Errorf("VerifyBinarySafe() unexpected error = %v", err)
				}

				if testCase.wantTarget != "" && resolvedPath != testCase.wantTarget {
					t.Errorf("VerifyBinarySafe() resolved path = %q, want %q", resolvedPath, testCase.wantTarget)
				}

				return
			}

			verifyBinaryError(t, err, testCase.errType)
		})
	}
}

func TestVerifyBinarySafe_WorldWritableSymlink(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	target := filepath.Join(tmpDir, "target")

	writeErr := os.WriteFile(target, []byte(testVMName), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to create target file: %v", writeErr)
	}

	symlink := filepath.Join(tmpDir, "symlink")

	symErr := os.Symlink(target, symlink)
	if symErr != nil {
		t.Fatalf("failed to create symlink: %v", symErr)
	}

	// Make the symlink itself world-writable — intentional: this test verifies
	// that verifyBinarySafe rejects world-writable binaries
	// (ErrWorldWritableBinary). The perm is the test's subject, and gosec's
	// file-permission rule targets production code.
	chmodErr := os.Chmod(symlink, testWorldWritableSymlinkPerm) // #nosec G302
	if chmodErr != nil {
		t.Fatalf("failed to chmod symlink: %v", chmodErr)
	}

	_, err := lima.VerifyBinarySafeFunc(symlink)
	if err == nil {
		t.Fatal("VerifyBinarySafe() expected error for world-writable symlink, got nil")
	}

	if !errors.Is(err, lima.ErrWorldWritableBinary) {
		t.Errorf("VerifyBinarySafe() error = %v, want ErrWorldWritableBinary", err)
	}
}

func TestVerifyBinarySafe_SymlinkRelativeTarget(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	// Named "limactl": symlink targets must be the expected binary name (or
	// the mise dispatcher) — resolveBinaryTarget rejects other names.
	target := filepath.Join(tmpDir, testLimactlBinary)

	writeErr := os.WriteFile(target, []byte(testVMName), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to create target file: %v", writeErr)
	}

	symlink := filepath.Join(tmpDir, "symlink")

	// Create symlink with RELATIVE target to cover the relative branch in resolveSymlink
	symErr := os.Symlink(testLimactlBinary, symlink)
	if symErr != nil {
		t.Fatalf("failed to create relative symlink: %v", symErr)
	}

	resolved, err := lima.VerifyBinarySafeFunc(symlink)
	if err != nil {
		t.Fatalf("VerifyBinarySafe() error = %v", err)
	}

	if resolved != target {
		t.Errorf("VerifyBinarySafe() resolved path = %q, want %q", resolved, target)
	}
}

// ── ResolveBinaryTarget (mise shim dispatch) ─────────────────────────────────

// createMiseShim creates a fake mise dispatcher named "mise" plus a symlink
// named "limactl" pointing at it, mirroring how mise installs limactl as a
// shim (a symlink to the multi-call dispatcher binary). Returns the
// dispatcher path and the shim path.
//
// The dispatcher is a shell script, so it cannot observe argv[0]: for
// shebang scripts the kernel replaces argv with
// [interpreter, scriptPath, args...], dropping the original argv[0].
// argv[0] preservation is therefore asserted at the helper level
// (TestResolveBinaryTarget_MiseShim) and at the exec-construction level
// (TestExecValidatedBinary_Argv0 — os/exec guarantees cmd.Args[0] becomes the
// child's argv[0]); the clean acceptance run with the real mise binary is the
// end-to-end proof.
func createMiseShim(t *testing.T, tmpDir string) (string, string) {
	t.Helper()

	dispatcher := helpers.CreateFakeScriptCommand(t, tmpDir, testShimDispatcherName,
		"echo "+testShimDispatchOutput+"\n")

	shim := filepath.Join(tmpDir, testLimactlBinary)

	symErr := os.Symlink(dispatcher, shim)
	if symErr != nil {
		t.Fatalf("failed to create shim symlink: %v", symErr)
	}

	return dispatcher, shim
}

// captureLogOutput redirects the standard logger's output to a buffer and
// returns the buffer plus an idempotent restore function. The logger is
// process-global, so two rules keep captures isolated from each other and
// from the rest of the package:
//
//  1. Swap windows must not overlap: callers serialize them with a shared
//     mutex (see TestShimWarningLogCapture). Overlapping windows leak one
//     test's log output into another's buffer — reproduced as a flake with
//     -race -count=20 before the windows were serialized.
//  2. Restore before reading the buffer: while the logger is installed,
//     concurrent tests' log.Printf can still write to it, and reading the
//     buffer concurrently is a data race (race-detector-visible; reproduced
//     on the pre-fix code by running a capture test concurrently with a
//     log-emitting test). The log package serializes writes with an internal
//     mutex that SetOutput also takes, and reads the writer under that mutex
//     at write time, so once restore returns no further writes to the buffer
//     can occur.
//
// Defer restore as well so failure paths close the window — t.Fatalf unwinds
// via runtime.Goexit, which still runs deferred calls — and call it
// explicitly before reading the buffer; the double call is safe because
// restore is idempotent. Assertions on the captured output must still be
// content-specific (testShimWarningFragment): log output from other tests
// can interleave into the buffer before restore, and fragment matching keeps
// those lines from causing false positives.
func captureLogOutput(t *testing.T) (*bytes.Buffer, func()) {
	t.Helper()

	var buf bytes.Buffer

	prev := log.Writer()

	log.SetOutput(&buf)

	var once sync.Once

	return &buf, func() { once.Do(func() { log.SetOutput(prev) }) }
}

// TestResolveBinaryTarget_MiseShim verifies the shim case: a symlink named
// limactl pointing at the mise dispatcher resolves to the dispatcher, and the
// returned argv[0] is the invoked binary name (limactl) — not the
// dispatcher's own path — so the dispatcher runs the correct CLI.
func TestResolveBinaryTarget_MiseShim(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	dispatcher, shim := createMiseShim(t, tmpDir)

	execPath, argv0, err := lima.ResolveBinaryTargetFunc(shim, lima.DefaultLimactlBinary)
	if err != nil {
		t.Fatalf("ResolveBinaryTarget() error = %v", err)
	}

	if execPath != dispatcher {
		t.Errorf("ResolveBinaryTarget() exec path = %q, want %q", execPath, dispatcher)
	}

	if argv0 != testLimactlBinary {
		t.Errorf("ResolveBinaryTarget() argv[0] = %q, want %q (the invoked name, not the dispatcher path)",
			argv0, testLimactlBinary)
	}
}

// TestResolveBinaryTarget_SymlinkCycle verifies a symlink cycle is rejected
// instead of spinning forever: iterative symlink resolution is bounded by a
// hop limit.
func TestResolveBinaryTarget_SymlinkCycle(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	linkA := filepath.Join(tmpDir, "link-a")
	linkB := filepath.Join(tmpDir, "link-b")

	symErr := os.Symlink(linkB, linkA)
	if symErr != nil {
		t.Fatalf("failed to create symlink: %v", symErr)
	}

	symErr = os.Symlink(linkA, linkB)
	if symErr != nil {
		t.Fatalf("failed to create symlink: %v", symErr)
	}

	_, _, err := lima.ResolveBinaryTargetFunc(linkA, lima.DefaultLimactlBinary)
	if !errors.Is(err, lima.ErrSymlinkChainTooDeep) {
		t.Errorf("ResolveBinaryTarget() error = %v, want ErrSymlinkChainTooDeep", err)
	}
}

// TestShimDispatchWarning verifies the warning message for the shim case
// names the shim path, the dispatcher target, and the invoked binary name.
// The once-per-transport-instance guard around the emission (warnShimDispatch)
// is exercised at the transport level by TestLocalTransportRun_MiseShim; the
// message construction is what this test pins.
func TestShimDispatchWarning(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	msg := lima.ShimDispatchWarningFunc("/shims/limactl", "/bin/mise", testLimactlBinary)

	for _, want := range []string{"/shims/limactl", "/bin/mise", testLimactlBinary, testShimDispatcherName} {
		if !strings.Contains(msg, want) {
			t.Errorf("ShimDispatchWarning() = %q, want it to contain %q", msg, want)
		}
	}
}

// TestExecValidatedBinary_Argv0 verifies the exec construction: cmd.Path is
// exactly the validated target (the exec'd binary is the validated one — no
// TOCTOU swap window) and cmd.Args[0] is the argv[0] parameter. os/exec
// guarantees cmd.Args[0] becomes the child's argv[0] — this is how the mise
// dispatcher receives the invoked name.
func TestExecValidatedBinary_Argv0(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cmd := lima.ExecValidatedBinaryFunc(t.Context(), "/validated/limactl", testLimactlBinary,
		[]string{testListCommand})

	if cmd.Path != "/validated/limactl" {
		t.Errorf("cmd.Path = %q, want %q", cmd.Path, "/validated/limactl")
	}

	wantArgs := []string{testLimactlBinary, testListCommand}
	if !slices.Equal(cmd.Args, wantArgs) {
		t.Errorf("cmd.Args = %v, want %v", cmd.Args, wantArgs)
	}
}

// TestShimWarningLogCapture pins the shim-warning detection mechanism at the
// transport level: the warning IS emitted (exactly once) when the transport
// execs through a mise shim, and is NOT emitted for a regular binary (no
// false positive). The SSH transport's wiring of the same mechanism is the
// third subtest.
//
// The three scenarios are subtests of one parent so they share a mutex — a
// function-local variable captured by the subtest closures. Each scenario
// swaps the process-global logger (captureLogOutput); overlapping swap
// windows leak one scenario's warning into another's buffer — a real flake
// source under scheduler jitter (reproduced with -race -count=20 before the
// windows were serialized: warnings landed in the wrong buffers, counts of
// 0 and 2 instead of 1). The mutex serializes the capture+Run+assert+restore
// sequences so the windows cannot interleave. The subtests still call
// t.Parallel() — the paralleltest linter requires it of subtests — and block
// on the mutex instead. A package-level mutex is not an option:
// gochecknoglobals rejects every package-level variable except fixed
// exceptions, and //nolint / .golangci.yaml edits are prohibited.
//
// The mutex isolates the scenarios from each other only: other tests in the
// package log concurrently (e.g., Service.StopInstance's log.Printf), and
// reading a captured buffer while the logger is installed races with those
// writes — race-detector-visible, and the serialization makes each scenario's
// window intact (no sibling SetOutput cuts it short), so every scenario must
// restore before reading its buffer (captureLogOutput rule 2).
func TestShimWarningLogCapture(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var captureMu sync.Mutex

	t.Run("LocalTransportRun_MiseShim", func(t *testing.T) {
		t.Parallel()

		testLocalMiseShimWarning(t, &captureMu)
	})

	t.Run("LocalTransportRun_NoShimWarning", func(t *testing.T) {
		t.Parallel()

		testNoShimWarning(t, &captureMu)
	})

	t.Run("SSHTransportRun_MiseShim", func(t *testing.T) {
		t.Parallel()

		testSSHMiseShimWarning(t, &captureMu)
	})
}

// testLocalMiseShimWarning runs the local-transport mise-shim scenario under
// the shared capture mutex: the transport resolves limactl → mise dispatcher,
// warns about the dispatch, and execs it. The dispatcher is a shell script,
// so it echoes fixed output (argv[0] is not observable from a shebang script
// — see createMiseShim); argv[0] preservation itself is pinned by
// TestResolveBinaryTarget_MiseShim and TestExecValidatedBinary_Argv0.
//
// The warning assertions pin the detection mechanism end to end: the
// transport emits the warning exactly once in the dispatcher case. Run is
// called twice to prove the per-transport-instance once-guard holds.
//
// The deferred restore runs before the deferred unlock (LIFO), so the
// logger swap is always closed before the mutex is released.
func testLocalMiseShimWarning(t *testing.T, captureMu *sync.Mutex) {
	t.Helper()

	captureMu.Lock()
	defer captureMu.Unlock()

	tmpDir := t.TempDir()

	_, shim := createMiseShim(t, tmpDir)

	transport := lima.NewLocalTransport(lima.LocalTransportOptions{
		Path:        shim,
		Home:        "",
		Environment: nil,
		WaitDelay:   30 * time.Second,
	})

	logged, restore := captureLogOutput(t)
	defer restore()

	out, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	if out != testShimDispatchOutput+"\n" {
		t.Errorf("Run output = %q, want %q", out, testShimDispatchOutput+"\n")
	}

	// Second Run through the same transport: the once-guard must hold —
	// the warning is emitted exactly once, not per call.
	out, err = transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("second Run error = %v", err)
	}

	if out != testShimDispatchOutput+"\n" {
		t.Errorf("second Run output = %q, want %q", out, testShimDispatchOutput+"\n")
	}

	// Close the swap window before reading the buffer (captureLogOutput rule 2).
	restore()

	if got := strings.Count(logged.String(), testShimWarningFragment); got != 1 {
		t.Errorf("shim warning count = %d, want 1 (emitted once per transport instance); captured log: %q",
			got, logged.String())
	}
}

// testNoShimWarning runs the no-false-positive scenario under the shared
// capture mutex: a transport exec'ing a regular (non-shim) binary must not
// emit the shim warning — argv[0] equals the exec path, so the transport's
// dispatcher-case check stays silent.
func testNoShimWarning(t *testing.T, captureMu *sync.Mutex) {
	t.Helper()

	captureMu.Lock()
	defer captureMu.Unlock()

	tmpDir := t.TempDir()

	regular := helpers.CreateFakeScriptCommand(t, tmpDir, testLimactlBinary, "echo ok\n")

	transport := lima.NewLocalTransport(lima.LocalTransportOptions{
		Path:        regular,
		Home:        "",
		Environment: nil,
		WaitDelay:   30 * time.Second,
	})

	logged, restore := captureLogOutput(t)
	defer restore()

	out, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	if out != "ok\n" {
		t.Errorf("Run output = %q, want %q", out, "ok\n")
	}

	// Close the swap window before reading the buffer (captureLogOutput rule 2).
	restore()

	if strings.Contains(logged.String(), testShimWarningFragment) {
		t.Errorf("shim warning emitted for a non-shim binary; captured log: %q", logged.String())
	}
}

// testSSHMiseShimWarning runs the SSH-transport mise-shim scenario under the
// shared capture mutex: an ssh resolved through a real shim symlink (named
// ssh → mise dispatcher) triggers the dispatch warning exactly once, like
// the local transport. The dispatcher is a shell script, so argv[0] is not
// observable from it (the kernel replaces argv for shebang scripts); the
// warning emission is this transport's proof that the detection mechanism is
// wired into runRemote.
func testSSHMiseShimWarning(t *testing.T, captureMu *sync.Mutex) {
	t.Helper()

	captureMu.Lock()
	defer captureMu.Unlock()

	tmpDir := t.TempDir()

	dispatcher := helpers.CreateFakeScriptCommand(t, tmpDir, testShimDispatcherName,
		"echo "+testShimDispatchOutput+"\n")

	fakeSSH := filepath.Join(tmpDir, testSSHBinary)

	symErr := os.Symlink(dispatcher, fakeSSH)
	if symErr != nil {
		t.Fatalf("failed to create ssh shim symlink: %v", symErr)
	}

	opts := testSSHTransportOptions()
	opts.SSHPath = fakeSSH
	opts.Target = testSSHTarget
	opts.LimactlPath = testRemoteLimactlPath
	opts.WaitDelay = time.Second

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	logged, restore := captureLogOutput(t)
	defer restore()

	out, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	if out != testShimDispatchOutput+"\n" {
		t.Errorf("Run output = %q, want %q", out, testShimDispatchOutput+"\n")
	}

	// Close the swap window before reading the buffer (captureLogOutput rule 2).
	restore()

	if got := strings.Count(logged.String(), testShimWarningFragment); got != 1 {
		t.Errorf("shim warning count = %d, want 1 (emitted once per transport instance); captured log: %q",
			got, logged.String())
	}
}

// TestLocalTransportRun_SymlinkUnexpectedTarget verifies name validation: a
// symlink named limactl pointing at a binary with an unrelated name is
// rejected with a distinct error — not ErrWorldWritableBinary.
func TestLocalTransportRun_SymlinkUnexpectedTarget(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	evil := helpers.CreateFakeScriptCommand(t, tmpDir, "evil", "echo evil\n")

	shim := filepath.Join(tmpDir, testLimactlBinary)

	symErr := os.Symlink(evil, shim)
	if symErr != nil {
		t.Fatalf("failed to create symlink: %v", symErr)
	}

	transport := lima.NewLocalTransport(lima.LocalTransportOptions{
		Path:        shim,
		Home:        "",
		Environment: nil,
		WaitDelay:   30 * time.Second,
	})

	_, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if !errors.Is(err, lima.ErrUnexpectedBinaryTarget) {
		t.Errorf("Run error = %v, want ErrUnexpectedBinaryTarget", err)
	}

	if errors.Is(err, lima.ErrWorldWritableBinary) {
		t.Errorf("Run error = %v, want a distinct error, not ErrWorldWritableBinary", err)
	}
}

// TestLocalTransportRun_SymlinkWorldWritableTarget verifies the existing
// invariant survives the shim fix: a symlink whose target is world-writable
// is still rejected with ErrWorldWritableBinary.
func TestLocalTransportRun_SymlinkWorldWritableTarget(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	target := helpers.CreateFakeScriptCommand(t, tmpDir, testLimactlBinary, "echo ok\n")

	// Intentional world-writable perm: this test verifies that the transport
	// rejects world-writable symlink targets (ErrWorldWritableBinary). The
	// perm is the test's subject, and gosec's file-permission rule targets
	// production code.
	chmodErr := os.Chmod(target, testWorldWritableFilePerm) // #nosec G302
	if chmodErr != nil {
		t.Fatalf("failed to chmod target: %v", chmodErr)
	}

	shim := filepath.Join(tmpDir, "shim")

	symErr := os.Symlink(target, shim)
	if symErr != nil {
		t.Fatalf("failed to create symlink: %v", symErr)
	}

	transport := lima.NewLocalTransport(lima.LocalTransportOptions{
		Path:        shim,
		Home:        "",
		Environment: nil,
		WaitDelay:   30 * time.Second,
	})

	_, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if !errors.Is(err, lima.ErrWorldWritableBinary) {
		t.Errorf("Run error = %v, want ErrWorldWritableBinary", err)
	}
}

type verifyBinaryPaths struct {
	tmpDir        string
	regular       string
	worldWritable string
	symlink       string
}

func setupVerifyBinarySafe(t *testing.T) verifyBinaryPaths {
	t.Helper()

	tmpDir := t.TempDir()

	// Named "limactl": symlink targets must be the expected binary name (or
	// the mise dispatcher) — resolveBinaryTarget rejects other names.
	regular := filepath.Join(tmpDir, testLimactlBinary)

	writeErr := os.WriteFile(regular, []byte(testVMName), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to create regular file: %v", writeErr)
	}

	worldWritable := filepath.Join(tmpDir, "world-writable")

	writeErr = os.WriteFile(worldWritable, []byte(testVMName), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to create world-writable file: %v", writeErr)
	}

	// Intentional world-writable perm: the tests built on this setup verify
	// that verifyBinarySafe rejects world-writable binaries
	// (ErrWorldWritableBinary). The perm is the test's subject, and gosec's
	// file-permission rule targets production code.
	chmodErr := os.Chmod(worldWritable, testWorldWritableFilePerm) // #nosec G302
	if chmodErr != nil {
		t.Fatalf("failed to chmod world-writable file: %v", chmodErr)
	}

	symlink := filepath.Join(tmpDir, "symlink")

	symErr := os.Symlink(regular, symlink)
	if symErr != nil {
		t.Fatalf("failed to create symlink: %v", symErr)
	}

	return verifyBinaryPaths{
		tmpDir:        tmpDir,
		regular:       regular,
		worldWritable: worldWritable,
		symlink:       symlink,
	}
}

func verifyBinaryError(t *testing.T, err error, errType string) {
	t.Helper()

	if err == nil {
		t.Error("VerifyBinarySafe() expected error, got nil")

		return
	}

	errStr := err.Error()
	if errType == "not found" && errStr != "" {
		return
	}

	if errType == "world-writable" && !errors.Is(err, lima.ErrWorldWritableBinary) {
		t.Errorf("VerifyBinarySafe() error = %v, want ErrWorldWritableBinary", err)
	}
}

// ── RedactArgs ───────────────────────────────────────────────────────────────

func redactArgsTests() []struct {
	name  string
	input []string
	want  []string
} {
	return append(redactArgsBasicTests(), redactArgsSensitiveTests()...)
}

func redactArgsBasicTests() []struct {
	name  string
	input []string
	want  []string
} {
	return []struct {
		name  string
		input []string
		want  []string
	}{
		{
			name:  "empty slice",
			input: []string{},
			want:  []string{},
		},
		{
			name:  "no sensitive keys",
			input: []string{testCPUSFlag, "4", testMemoryFlag, "8"},
			want:  []string{testCPUSFlag, "4", testMemoryFlag, "8"},
		},
		{
			name:  "key without value",
			input: []string{"--token"},
			want:  []string{"--token"},
		},
		{
			name:  "key with empty value",
			input: []string{"--token="},
			want:  []string{testRedactedArg},
		},
	}
}

func redactArgsSensitiveTests() []struct {
	name  string
	input []string
	want  []string
} {
	return []struct {
		name  string
		input []string
		want  []string
	}{
		{
			name:  "sensitive key TOKEN",
			input: []string{"--token=secret123"},
			want:  []string{testRedactedArg},
		},
		{
			name:  "sensitive key API_KEY",
			input: []string{"--api-key=mysecret"},
			want:  []string{"--api-key=(redacted)"},
		},
		{
			name:  "sensitive key PASSWORD",
			input: []string{"--password=pass123"},
			want:  []string{"--password=(redacted)"},
		},
		{
			name:  "sensitive key SECRET",
			input: []string{"--secret=topsecret"},
			want:  []string{"--secret=(redacted)"},
		},
		{
			name:  "sensitive key CREDENTIAL",
			input: []string{"--credential=file.txt"},
			want:  []string{"--credential=(redacted)"},
		},
		{
			name:  "sensitive key AUTH",
			input: []string{"--auth=bearer"},
			want:  []string{"--auth=(redacted)"},
		},
		{
			name:  "sensitive key PASSWD",
			input: []string{"--passwd=1234"},
			want:  []string{"--passwd=(redacted)"},
		},
		{
			name:  "mixed sensitive and non-sensitive",
			input: []string{testCPUSFlag, "4", "--token=secret", testMemoryFlag, "8"},
			want:  []string{testCPUSFlag, "4", "--token=(redacted)", testMemoryFlag, "8"},
		},
	}
}

func TestRedactArgs(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, testCase := range redactArgsTests() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := lima.RedactArgsFunc(testCase.input)
			if len(got) != len(testCase.want) {
				t.Errorf("RedactArgs() length = %d, want %d\ngot:  %v\nwant: %v", len(got), len(testCase.want), got, testCase.want)

				return
			}

			for i := range got {
				if got[i] != testCase.want[i] {
					t.Errorf("RedactArgs()[%d] = %q, want %q", i, got[i], testCase.want[i])
				}
			}
		})
	}
}

// ── ValidateSocketPath ───────────────────────────────────────────────────────

func TestValidateSocketPath(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name         string
		instanceName string
		home         string
		wantErr      bool
	}{
		{
			name:         "short name normal home",
			instanceName: testInstanceName,
			home:         "/Users/vinicius/.lima",
			wantErr:      false,
		},
		{
			name:         "empty home uses default",
			instanceName: testInstanceName,
			home:         "",
			wantErr:      false,
		},
		{
			name:         "very long home path",
			instanceName: testInstanceName,
			home:         "/Users/vinicius/some/very/long/path/to/lima/home/directory",
			wantErr:      false,
		},
		{
			name:         "extremely long home path",
			instanceName: testVMName,
			home:         "/this/is/a/very/very/very/very/very/very/very/very/very/very/very/very/very/very/very/very/long/path",
			wantErr:      true,
		},
		{
			name:         "extremely long instance name",
			instanceName: "this-is-a-very-long-instance-name-that-exceeds-reasonable-limits-and-should-fail-validation",
			home:         "/Users/vinicius/.lima",
			wantErr:      true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := lima.ValidateSocketPathFunc(testCase.instanceName, testCase.home)
			if (err != nil) != testCase.wantErr {
				t.Errorf("ValidateSocketPath() error = %v, wantErr %v", err, testCase.wantErr)
			}

			if testCase.wantErr && err != nil {
				if !errors.Is(err, lima.ErrSocketPathTooLong) {
					t.Errorf("ValidateSocketPath() error = %v, want ErrSocketPathTooLong", err)
				}
			}
		})
	}
}

// ── TypeConstants ────────────────────────────────────────────────────────────

func TestConsts(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	type constant struct {
		name string
		got  string
		want string
	}

	for _, testCase := range []constant{
		{"DefaultTtyFalseFlag", lima.DefaultTtyFalseFlag, "--tty=false"},
		{"DefaultSubCommandCreate", lima.DefaultSubCommandCreate, testSubCommandCreate},
		{"DefaultUnixPathMax", strconv.Itoa(lima.DefaultUnixPathMax), "104"},
		{"SensitiveArgSplitN", strconv.Itoa(lima.SensitiveArgSplitN), "2"},
	} {
		if testCase.got != testCase.want {
			t.Errorf("%s = %q, want %q", testCase.name, testCase.got, testCase.want)
		}
	}
}

// ── Errors ───────────────────────────────────────────────────────────────────

func errorTests() []struct {
	name string
	err  error
	want string
} {
	const worldWritableMsg = "world-writable"

	return []struct {
		name string
		err  error
		want string
	}{
		{
			name: "ErrUnsupportedLimactlVersion",
			err:  lima.UnsupportedLimactlVersionErr("1.0.0", "2.2.1"),
			want: "unsupported Limactl version",
		},
		{
			name: "ErrUnrecognizedVersionOutput",
			err:  lima.ErrUnrecognizedVersionOutput,
			want: "unrecognized Limactl version output",
		},
		{
			name: "ErrParseVersion",
			err:  lima.ErrParseVersion,
			want: "parse Limactl version",
		},
		{
			name: "ErrWorldWritableBinary",
			err:  lima.ErrWorldWritableBinary,
			want: worldWritableMsg,
		},
		{
			name: "ErrSocketPathTooLong",
			err:  lima.ErrSocketPathTooLong,
			want: "socket path too long",
		},
	}
}

func TestErrors(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, testCase := range errorTests() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if testCase.err == nil {
				t.Errorf("%s is nil, expected non-nil", testCase.name)

				return
			}

			msg := testCase.err.Error()
			if msg == "" {
				t.Errorf("%s.Error() is empty, want non-empty message", testCase.name)

				return
			}

			if !strings.Contains(msg, testCase.want) {
				t.Errorf("%s.Error() = %q, want to contain %q", testCase.name, msg, testCase.want)
			}
		})
	}

	// Verify all errors are unique (no pair wraps the same root).
	for idxA, errA := range errorTests() {
		for idxB, errB := range errorTests() {
			if idxA >= idxB {
				continue
			}

			if errors.Is(errA.err, errB.err) {
				t.Errorf("%s wraps %s — errors should be distinct", errA.name, errB.name)
			}
		}
	}
}

// ── RedactEnvValue ───────────────────────────────────────────────────────────

func redactEnvValueTests() []struct {
	name string
	key  string
	want bool
} {
	return append(redactEnvValueSensitiveTests(), redactEnvValueNonSensitiveTests()...)
}

func redactEnvValueSensitiveTests() []struct {
	name string
	key  string
	want bool
} {
	return []struct {
		name string
		key  string
		want bool
	}{
		{
			name: "TOKEN matches",
			key:  "LIMA_TOKEN",
			want: true,
		},
		{
			name: "SECRET matches",
			key:  "API_SECRET",
			want: true,
		},
		{
			name: "PASSWORD matches",
			key:  "DB_PASSWORD",
			want: true,
		},
		{
			name: "PASSWD matches",
			key:  "PASSWD",
			want: true,
		},
		{
			name: "KEY matches",
			key:  "MY_KEY",
			want: true,
		},
		{
			name: "CREDENTIAL matches",
			key:  "AWS_CREDENTIAL",
			want: true,
		},
		{
			name: "AUTH matches",
			key:  "AUTH_TOKEN",
			want: true,
		},
		{
			name: "api-key matches (lowercase)",
			key:  "api-key",
			want: true,
		},
	}
}

func redactEnvValueNonSensitiveTests() []struct {
	name string
	key  string
	want bool
} {
	return []struct {
		name string
		key  string
		want bool
	}{
		{
			name: "non-sensitive key",
			key:  "HOME",
			want: false,
		},
		{
			name: "non-sensitive key PATH",
			key:  "PATH",
			want: false,
		},
		{
			name: "non-sensitive key SHELL",
			key:  "SHELL",
			want: false,
		},
	}
}

func TestRedactEnvValue(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, testCase := range redactEnvValueTests() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := lima.RedactEnvValueFunc(testCase.key)
			if got != testCase.want {
				t.Errorf("RedactEnvValue(%q) = %v, want %v", testCase.key, got, testCase.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// ── SortedEnvironment ────────────────────────────────────────────────────────

func TestControllerSortedEnvironment(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := createFakeLimactl(t, tmpDir, "limactl version 2.2.1\n")

	client := lima.Controller{
		Path:          fakeLimactl,
		Home:          t.TempDir(),
		Environment:   map[string]string{"ZEBRA": "z", "ALPHA": "a", "MIDDLE": "m"},
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		VersionParser: testVersionFactory(),
		Transport:     nil,
	}

	// helpers.SortedMap must produce deterministic output regardless of Go map
	// iteration order. Run twice and compare.
	out1, err := client.Run(t.Context(), "--version")
	if err != nil {
		t.Fatalf("first Run error = %v", err)
	}

	out2, err := client.Run(t.Context(), "--version")
	if err != nil {
		t.Fatalf("second Run error = %v", err)
	}

	if out1 != out2 {
		t.Errorf("Run() output is non-deterministic: %q vs %q", out1, out2)
	}
}

// ── Run ──────────────────────────────────────────────────────────────────────

// createFakeLimactl creates a fake limactl script that responds to "--version" with the given output.
func createFakeLimactl(t *testing.T, tmpDir, versionOutput string) string {
	t.Helper()

	return helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"--version": versionOutput,
	})
}

// createFailingFakeLimactl creates a fake limactl script that always exits with status 1.
func createFailingFakeLimactl(t *testing.T, tmpDir string) string {
	t.Helper()

	return helpers.CreateFailingCommand(t, tmpDir, "limactl")
}

func TestControllerRunVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := createFakeLimactl(t, tmpDir, "limactl version "+testMinVersion+"\n")

	client := lima.Controller{
		Path:          fakeLimactl,
		Home:          t.TempDir(),
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,
		VersionParser: testVersionFactory(),
		Transport:     nil,
	}

	// Test --version
	out, err := client.Run(t.Context(), "--version")
	if err != nil {
		t.Fatalf("Run(--version) error = %v", err)
	}

	if out == "" {
		t.Fatal("Run(--version) returned empty output")
	}

	// Verify output can be parsed and matches expected version.
	ver, err := lima.ParseVersionOutputFunc(testVersionFactory(), out)
	if err != nil {
		t.Fatalf("ParseVersionOutput(%q) error = %v", out, err)
	}

	if ver.Original() == "" {
		t.Fatal("ParseVersionOutput returned empty version")
	}

	if ver.Original() != testMinVersion {
		t.Errorf("ParseVersionOutput() version = %q, want %q", ver.Original(), testMinVersion)
	}
}

func TestControllerRunInfo(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	// Lima resolves templates relative to the binary's location.
	// A copied binary can't find system templates, so we must use the
	// original limactl from PATH for this test.
	path, err := exec.LookPath("limactl")
	if err != nil {
		t.Skipf("limactl not found in PATH: %v", err)
	}

	client := lima.Controller{
		Path:          path,
		Home:          t.TempDir(),
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,
		VersionParser: testVersionFactory(),
		Transport:     nil,
	}

	// Test info command
	out, err := client.Run(t.Context(), "info")
	if err != nil {
		t.Fatalf("Run(info) error = %v", err)
	}

	if out == "" {
		t.Fatal("Run(info) returned empty output")
	}

	// Verify key fields are present in output
	if !strings.Contains(out, "name") {
		t.Log("Run(info) output missing 'name' field (may vary by Lima version)")
	}
}

func TestControllerListInstances(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	path, err := exec.LookPath("limactl")
	if err != nil {
		t.Skipf("limactl not found in PATH: %v", err)
	}

	client := lima.Controller{
		Path:          path,
		Home:          t.TempDir(),
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,
		VersionParser: testVersionFactory(),
		Transport:     nil,
	}

	// Test list command — may return empty if no instances exist
	out, err := client.Run(t.Context(), "list", "--json")
	if err != nil {
		t.Fatalf("Run(list --json) error = %v", err)
	}

	// Output may be empty (no instances) or valid JSON array
	if out != "" {
		if !strings.HasPrefix(out, "[") || !strings.HasSuffix(strings.TrimSpace(out), "]") {
			t.Errorf("Run(list --json) output = %q, want JSON array", out)
		}
	}
}

func TestControllerRunHelp(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Create a fake that responds to --help with a help message.
	fakeHelpScript := `#!/bin/sh
if [ "$1" = "--version" ]; then
	echo "limactl version 2.2.1"
elif [ "$1" = "--help" ]; then
	echo "Usage: limactl [command]"
else
	exit 0
fi
`

	fakeHelpBin := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl", fakeHelpScript)

	client := lima.Controller{
		Path:          fakeHelpBin,
		Home:          t.TempDir(),
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,
		VersionParser: testVersionFactory(),
		Transport:     nil,
	}

	// Test help command (should succeed and return output).
	out, err := client.Run(t.Context(), "--help")
	if err != nil {
		t.Fatalf("Run(--help) error = %v", err)
	}

	if out == "" {
		t.Fatal("Run(--help) returned empty output")
	}
}

func TestControllerRunInvalidCommand(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := createFailingFakeLimactl(t, tmpDir)

	client := lima.Controller{
		Path:          fakeLimactl,
		Home:          t.TempDir(),
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,
		VersionParser: testVersionFactory(),
		Transport:     nil,
	}

	// Test invalid command (should fail)
	_, err := client.Run(t.Context(), "invalid-command-that-does-not-exist")
	if err == nil {
		t.Fatal("Run(invalid-command) expected error, got nil")
	}

	// Verify error is a CommandError
	if _, ok := errors.AsType[*lima.CommandError](err); !ok {
		t.Errorf("Run(invalid-command) error = %T, want *lima.CommandError", err)
	}
}

// ── Run Error ────────────────────────────────────────────────────────────────

func TestControllerRunBinaryNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	client := lima.Controller{
		Path:          "nonexistent-limactl-binary",
		Home:          t.TempDir(),
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,
		VersionParser: testVersionFactory(),
		Transport:     nil,
	}

	_, err := client.Run(t.Context(), "--version")
	if err == nil {
		t.Fatal("Run with nonexistent binary expected error, got nil")
	}

	if !strings.Contains(err.Error(), "limactl binary not found in PATH") {
		t.Errorf("Run(nonexistent binary) error = %v, want error containing 'limactl binary not found in PATH'", err)
	}
}

func TestControllerRunWithHome(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := createFakeLimactl(t, tmpDir, "limactl version 2.2.1\n")

	client := lima.Controller{
		Path:          fakeLimactl,
		Home:          t.TempDir(),
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,
		VersionParser: testVersionFactory(),
		Transport:     nil,
	}

	_, err := client.Run(t.Context(), "--version")
	if err != nil {
		t.Fatalf("Run with Home error = %v", err)
	}
}

// TestControllerRunRelativePath uses a relative path to trigger exec.LookPath.
// It does not use t.Parallel() because it modifies PATH which affects
// exec.LookPath calls in all concurrently running tests.
func TestControllerRunRelativePath(t *testing.T) {
	helpers.SkipTestUnit(t)

	tmpDir := t.TempDir()
	_ = createFakeLimactl(t, tmpDir, "limactl version 2.2.1\n")

	t.Setenv("PATH", tmpDir+":"+os.Getenv("PATH"))

	// Use relative path to trigger exec.LookPath
	client := lima.Controller{
		Path:          testLimactlBinary,
		Home:          t.TempDir(),
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,
		VersionParser: testVersionFactory(),
		Transport:     nil,
	}

	_, err := client.Run(t.Context(), "--version")
	if err != nil {
		t.Fatalf("Run with relative path error = %v", err)
	}
}

func TestControllerRunContextCancelled(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	// Create a fake limactl that blocks (sleep) so context cancellation is detected.
	fakeScript := `#!/bin/sh
if [ "$1" = "--version" ]; then
	echo "limactl version 2.2.1"
else
	exec sleep 3600
fi
`

	fakeLimactl := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl", fakeScript)

	client := lima.Controller{
		Path:          fakeLimactl,
		Home:          tmpDir,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,
		VersionParser: testVersionFactory(),
		Transport:     nil,
	}

	// Cancel context once the command starts.
	ctx, cancel := context.WithCancel(t.Context())

	started := make(chan struct{})

	var runErr error

	var waitGroup sync.WaitGroup
	waitGroup.Add(1)

	waitGroup.Go(func() {
		defer waitGroup.Done()

		close(started)

		_, runErr = client.Run(ctx, "info")
	})

	<-started // wait for command to actually start
	cancel()
	waitGroup.Wait() // wait for Run to finish

	if runErr == nil {
		t.Fatal("Run with cancelled context expected error, got nil")
	}
}

// ── Version Error ────────────────────────────────────────────────────────────

func TestControllerVersionError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	client := lima.Controller{
		Path:          "/nonexistent/path/to/limactl",
		Home:          t.TempDir(),
		NamePrefix:    testVMName,
		VersionParser: testVersionFactory(),
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,

		Transport: nil,
	}

	_, err := client.Version(t.Context())
	if err == nil {
		t.Fatal("Version with nonexistent binary expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// ── Version ──────────────────────────────────────────────────────────────────

func TestControllerVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := createFakeLimactl(t, tmpDir, "limactl version 2.2.1\n")

	client := lima.Controller{
		Path:          fakeLimactl,
		Home:          t.TempDir(),
		NamePrefix:    testVMName,
		VersionParser: testVersionFactory(),
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,

		Transport: nil,
	}

	v, err := client.Version(t.Context())
	if err != nil {
		t.Fatalf("Version() error = %v", err)
	}

	if v.Original() == "" {
		t.Fatal("Version() returned empty version")
	}
}

func TestControllerCheckVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := createFakeLimactl(t, tmpDir, "limactl version 2.3.0\n")

	client := lima.Controller{
		Path:          fakeLimactl,
		Home:          tmpDir,
		NamePrefix:    testVMName,
		VersionParser: testVersionFactory(),
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,

		Transport: nil,
	}

	warn, err := client.CheckVersion(t.Context())
	if err != nil {
		t.Fatalf("CheckVersion() error = %v", err)
	}

	if warn != "" {
		t.Errorf("CheckVersion() warning = %q, want empty for version in range", warn)
	}
}

func TestControllerCheckVersion_BelowMinimum(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := createFakeLimactl(t, tmpDir, "limactl version 2.2.0\n")

	client := lima.Controller{
		Path:          fakeLimactl,
		Home:          tmpDir,
		NamePrefix:    testVMName,
		VersionParser: testVersionFactory(),
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,

		Transport: nil,
	}

	_, err := client.CheckVersion(t.Context())
	if err == nil {
		t.Fatal("CheckVersion() expected error for version below minimum, got nil")
	}

	if !strings.Contains(err.Error(), "unsupported Limactl version") {
		t.Errorf("CheckVersion() error = %v, want unsupported Limactl version", err)
	}
}

func TestControllerCheckVersion_AboveMaximum(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := createFakeLimactl(t, tmpDir, "limactl version 3.0.0\n")

	client := lima.Controller{
		Path:          fakeLimactl,
		Home:          tmpDir,
		NamePrefix:    testVMName,
		VersionParser: testVersionFactory(),
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,

		Transport: nil,
	}

	warn, err := client.CheckVersion(t.Context())
	if err != nil {
		t.Fatalf("CheckVersion() unexpected error = %v", err)
	}

	if warn == "" {
		t.Fatal("CheckVersion() expected warning for version above maximum, got empty string")
	}
}

func TestControllerCheckVersion_VersionError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	// Create a fake limactl that errors on --version
	fakeScript := `#!/bin/sh
if [ "$1" = "--version" ]; then
	echo "error" >&2
	exit 1
fi
`

	fakeLimactl := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl", fakeScript)

	client := lima.Controller{
		Path:          fakeLimactl,
		Home:          tmpDir,
		NamePrefix:    testVMName,
		VersionParser: testVersionFactory(),
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,

		Transport: nil,
	}

	_, err := client.CheckVersion(t.Context())
	if err == nil {
		t.Fatal("CheckVersion() expected error when Version() fails, got nil")
	}
}

// TestValidateLimactlVersionGate verifies the production version bounds:
// 2.2.x is rejected (the snapshot subcommands require 2.3.0+) and 2.3.x is
// accepted without warning.
func TestValidateLimactlVersionGate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	minVersion := mustParseVersion(lima.MinLimactlVersion)
	maxVersion := mustParseVersion(lima.MaxTestedLimactlVersion)

	for _, testCase := range []struct {
		installed string
		wantErr   bool
	}{
		{installed: "2.2.0", wantErr: true},
		{installed: "2.2.1", wantErr: true},
		{installed: "2.3.0", wantErr: false},
		{installed: "2.3.1", wantErr: false},
	} {
		t.Run(testCase.installed, func(t *testing.T) {
			t.Parallel()

			installed := mustParseVersion(testCase.installed)

			warn, err := lima.ValidateLimactlVersionFunc(installed, minVersion, maxVersion)

			if testCase.wantErr {
				if !errors.Is(err, lima.ErrUnsupportedLimactlVersion) {
					t.Errorf("ValidateLimactlVersion(%q) error = %v, want ErrUnsupportedLimactlVersion",
						testCase.installed, err)
				}

				return
			}

			if err != nil {
				t.Errorf("ValidateLimactlVersion(%q) error = %v, want nil", testCase.installed, err)
			}

			if warn != "" {
				t.Errorf("ValidateLimactlVersion(%q) warning = %q, want empty", testCase.installed, warn)
			}
		})
	}
}

// ── TypeConstants ────────────────────────────────────────────────────────────

func TestTypeConstants(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	typeConstants := []struct {
		name string
		got  string
		want string
	}{
		{"ArchX86_64", string(lima.ArchX86_64), testArchX86_64},
		{"ArchAARCH64", string(lima.ArchAARCH64), testHostArch},
		{"InstanceTypeQEMU", string(lima.InstanceTypeQEMU), "qemu"},
		{"InstanceTypeVZ", string(lima.InstanceTypeVZ), "vz"},
		{"DiskFormatQcow2", string(lima.DiskFormatQcow2), "qcow2"},
		{"DiskFormatRaw", string(lima.DiskFormatRaw), "raw"},
		{"MountTypeReverseSSHFS", string(lima.MountTypeReverseSSHFS), "reverse-sshfs"},
		{"MountTypeVirtioFS", string(lima.MountTypeVirtioFS), "virtiofs"},
		{"NetworkModeCreateUserV2", string(lima.NetworkModeCreateUserV2), "user-v2"},
		{"NetworkModeCreateShared", string(lima.NetworkModeCreateShared), lima.TestSharedMode},
	}

	for _, testCase := range typeConstants {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if testCase.got != testCase.want {
				t.Errorf("%s = %q, want %q", testCase.name, testCase.got, testCase.want)
			}
		})
	}
}

// ── BuildCommandError ────────────────────────────────────────────────────────

func TestBuildCommandError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	err := lima.BuildCommandErrorFunc(
		t.Context(),
		"limactl",
		[]string{testSubCommandCreate, "vm"},
		"",
		"error happened",
		errExit,
	)
	if err == nil {
		t.Fatal("BuildCommandError() returned nil")
	}

	if _, ok := errors.AsType[*lima.CommandError](err); !ok {
		t.Errorf("BuildCommandError() error = %T, want *lima.CommandError", err)
	}
}

func TestBuildCommandError_ContextCancelled(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := lima.BuildCommandErrorFunc(ctx, "limactl", []string{testSubCommandCreate}, "", "", nil)
	if err == nil {
		t.Fatal("BuildCommandError() expected context error, got nil")
	}

	if !strings.Contains(err.Error(), "context") {
		t.Errorf("BuildCommandError() error = %v, want to contain %q", err, "context")
	}

	if _, ok := errors.AsType[*lima.CommandError](err); ok {
		t.Error("BuildCommandError() should not return CommandError for cancelled context")
	}
}

// ── SanitizeStderrLines ──────────────────────────────────────────────────────

func TestSanitizeStderrLines(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := `time="2026-07-27T07:54:14+02:00" level=error msg="Download failed"
time="2026-07-27T07:54:14+02:00" level=info msg="starting"
time="2026-07-27T07:54:14+02:00" level=fatal msg="out of disk"
time="2026-07-27T07:54:14+02:00" level=debug msg="debug message"
time="2026-07-27T07:54:14+02:00" level=trace msg="trace message"
1.23 GiB / 4.00 GiB [====>-----] 30.00%
raw line without format`

	lines := lima.SanitizeStderrLinesFunc(input)

	if len(lines) != 4 {
		t.Errorf("SanitizeStderrLines() returned %d lines, want 4", len(lines))
	}
}

// ── UnquoteMessage ───────────────────────────────────────────────────────────

func TestUnquoteMessage(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "quoted string",
			input: `"hello world"`,
			want:  testHelloWorld,
		},
		{
			name:  "unquoted string",
			input: `hello world`,
			want:  testHelloWorld,
		},
		{
			name:  "quoted with escape",
			input: `"hello\nworld"`,
			want:  "hello\nworld",
		},
	}

	for _, testCase := range tests {
		got := lima.UnquoteMessageFunc(testCase.input)

		if got != testCase.want {
			t.Errorf("UnquoteMessage(%q) = %q, want %q", testCase.input, got, testCase.want)
		}
	}
}

// ── DecodeFallback ───────────────────────────────────────────────────────────

func TestDecodeFallback(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := `"hello\nworld`

	result := lima.DecodeFallbackFunc(input)

	if result == "" {
		t.Error("DecodeFallback() returned empty string")
	}
}

// ── HasCommandErrorReason ────────────────────────────────────────────────────

func TestHasCommandErrorReason(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cmdErr := &lima.CommandError{
		Binary:   testLimactlBinary,
		Args:     []string{lima.TestDiskKey, testSubCommandCreate},
		ExitCode: -1,
		Stdout:   "",
		Stderr:   `time="2026-07-27T07:54:14+02:00" level=fatal msg="disk already exists"`,
		Cause:    nil,
	}

	if !lima.HasCommandErrorReasonFunc(cmdErr, "already exists") {
		t.Error("HasCommandErrorReason() should return true for matching reason")
	}

	if lima.HasCommandErrorReasonFunc(cmdErr, "not found") {
		t.Error("HasCommandErrorReason() should return false for non-matching reason")
	}
}

// ── SortedMap ────────────────────────────────────────────────────────────────

func TestSortedMap(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := map[string]string{
		"z": "3",
		"a": "1",
		"m": "2",
	}

	result := lima.SortedMapFunc(input)

	if len(result) != 3 {
		t.Fatalf("SortedMap() returned %d keys, want 3", len(result))
	}

	if result[0] != "a=1" {
		t.Errorf("SortedMap()[0] = %q, want %q", result[0], "a=1")
	}

	if result[2] != "z=3" {
		t.Errorf("SortedMap()[2] = %q, want %q", result[2], "z=3")
	}
}

// ── LogLine ──────────────────────────────────────────────────────────────────

func TestLogLineString(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name    string
		level   string
		message string
		want    string
	}{
		{
			name:    "empty level",
			level:   "",
			message: testHello,
			want:    testHello,
		},
		{
			name:    "info level",
			level:   lima.TestInfoCommand,
			message: testHello,
			want:    testHello,
		},
		{
			name:    "error level",
			level:   "error",
			message: "fail",
			want:    "error: fail",
		},
		{
			name:    "fatal level",
			level:   "fatal",
			message: "critical",
			want:    "fatal: critical",
		},
	}

	for _, testCase := range tests {
		line := lima.LogLine{Level: testCase.level, Message: testCase.message}

		got := line.String()

		if got != testCase.want {
			t.Errorf("LogLine{%q, %q}.String() = %q, want %q", testCase.level, testCase.message, got, testCase.want)
		}
	}
}

// ── CommandError.Details ─────────────────────────────────────────────────────

func TestCommandErrorDetails(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cmdErr := &lima.CommandError{
		Binary:   testLimactlBinary,
		Args:     []string{testSubCommandCreate, "vm"},
		ExitCode: 1,
		Stdout:   "",
		Stderr:   `time="2026-07-27T07:54:14+02:00" level=fatal msg="out of disk"`,
		Cause:    errExitStatus,
	}

	details := cmdErr.Details()

	if details == "" {
		t.Error("Details() returned empty string")
	}
}

// ── CommandError.Unwrap ──────────────────────────────────────────────────────

func TestCommandErrorUnwrap(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cause := errOriginal
	cmdErr := &lima.CommandError{
		Binary:   testLimactlBinary,
		Args:     []string{testSubCommandCreate, "vm"},
		ExitCode: 1,
		Stdout:   "",
		Stderr:   "stderr",
		Cause:    cause,
	}

	unwrapped := cmdErr.Unwrap()

	if !errors.Is(unwrapped, cause) {
		t.Errorf("Unwrap() = %v, want %v", unwrapped, cause)
	}
}

// ── NewController ──────────────────────────────────────────────────────────────

func TestNewController(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	opts := lima.ControllerOptions{
		Path:          "/usr/local/bin/limactl",
		Home:          "/tmp/lima-home",
		Environment:   map[string]string{testEnvKey: testEnvValue},
		NamePrefix:    "test-",
		VersionParser: testVersionFactory(),
		WaitDelay:     10 * time.Second,
		MinVersion:    mustParseVersion("2.0.0"),
		MaxVersion:    mustParseVersion("3.0.0"),

		Transport: nil,
	}

	ctrl := lima.NewController(opts)

	if ctrl.Path != opts.Path {
		t.Errorf("Controller.Path = %q, want %q", ctrl.Path, opts.Path)
	}

	if ctrl.Home != opts.Home {
		t.Errorf("Controller.Home = %q, want %q", ctrl.Home, opts.Home)
	}

	if ctrl.NamePrefix != opts.NamePrefix {
		t.Errorf("Controller.NamePrefix = %q, want %q", ctrl.NamePrefix, opts.NamePrefix)
	}

	if ctrl.WaitDelay != opts.WaitDelay {
		t.Errorf("Controller.WaitDelay = %v, want %v", ctrl.WaitDelay, opts.WaitDelay)
	}

	if ctrl.MinVersion != opts.MinVersion {
		t.Errorf("Controller.MinVersion = %q, want %q", ctrl.MinVersion, opts.MinVersion)
	}

	if ctrl.MaxVersion != opts.MaxVersion {
		t.Errorf("Controller.MaxVersion = %q, want %q", ctrl.MaxVersion, opts.MaxVersion)
	}

	if ctrl.Environment[testEnvKey] != testEnvValue {
		t.Errorf("Controller.Environment[%s] = %q, want %q", testEnvKey, ctrl.Environment[testEnvKey], testEnvValue)
	}
}

// ── resolveSymlink ─────────────────────────────────────────────────────────────

func TestResolveSymlink(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Test with non-existent path (Readlink error)
	_, err := lima.ResolveSymlinkFunc("/nonexistent/symlink/path")
	if err == nil {
		t.Fatal("ResolveSymlink() expected error for non-existent path, got nil")
	}

	if !strings.Contains(err.Error(), "read symlink") {
		t.Errorf("ResolveSymlink() error = %v, want to contain 'read symlink'", err)
	}
}

// ── VerifyBinarySafe TOCTOU ────────────────────────────────────────────────────

func TestVerifyBinarySafe_SymlinkTargetDeleted(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	target := filepath.Join(tmpDir, "target")
	symlink := filepath.Join(tmpDir, "symlink")

	// Create target and symlink
	writeErr := os.WriteFile(target, []byte(testVMName), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to create target file: %v", writeErr)
	}

	symErr := os.Symlink(target, symlink)
	if symErr != nil {
		t.Fatalf("failed to create symlink: %v", symErr)
	}

	// Delete the target to simulate TOCTOU race
	deleteErr := os.Remove(target)
	if deleteErr != nil {
		t.Fatalf("failed to delete target: %v", deleteErr)
	}

	_, err := lima.VerifyBinarySafeFunc(symlink)
	if err == nil {
		t.Fatal("VerifyBinarySafe() expected error for deleted symlink target, got nil")
	}

	if !strings.Contains(err.Error(), "symlink target") && !strings.Contains(err.Error(), "not found") {
		t.Errorf("VerifyBinarySafe() error = %v, want to contain 'symlink target' or 'not found'", err)
	}
}

// ── SanitizeStderrLines progress noise ─────────────────────────────────────────

func TestSanitizeStderrLines_ProgressNoise(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := `1.23 GiB / 4.00 GiB [====>-----] 30.00%
0.50 GiB / 4.00 GiB [===>--------] 12.50%
raw line`

	lines := lima.SanitizeStderrLinesFunc(input)

	if len(lines) != 1 {
		t.Errorf("SanitizeStderrLines() returned %d lines, want 1 (progress lines should be filtered)", len(lines))
	}

	if len(lines) > 0 && lines[0].Message != "raw line" {
		t.Errorf("SanitizeStderrLines()[0].Message = %q, want %q", lines[0].Message, "raw line")
	}
}

func TestSanitizeStderrLines_ProgressNoiseWithCarriageReturn(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := "downloading...\r\nnormal line"

	lines := lima.SanitizeStderrLinesFunc(input)

	if len(lines) != 1 {
		t.Errorf("SanitizeStderrLines() returned %d lines, want 1 (carriage return line should be filtered)", len(lines))
	}

	if len(lines) > 0 && lines[0].Message != "normal line" {
		t.Errorf("SanitizeStderrLines()[0].Message = %q, want %q", lines[0].Message, "normal line")
	}
}

// ── UnquoteMessage truncated quote ─────────────────────────────────────────────

func TestUnquoteMessage_TruncatedQuote(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Truncated quote forces DecodeFallback branch
	input := `"hello`

	result := lima.UnquoteMessageFunc(input)

	if result != testHello {
		t.Errorf("UnquoteMessage(%q) = %q, want %q", input, result, testHello)
	}
}

// ── DecodeFallback table-driven ────────────────────────────────────────────────

func TestDecodeFallback_Escapes(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "newline escape",
			input: `"hello\nworld`,
			want:  "hello\nworld",
		},
		{
			name:  "tab escape",
			input: `"hello\tworld`,
			want:  "hello\tworld",
		},
		{
			name:  "carriage return escape (dropped)",
			input: `"hello\rworld`,
			want:  "helloworld",
		},
		{
			name:  "unknown escape char",
			input: `"hello\xworld`,
			want:  "helloxworld",
		},
		{
			name:  "multiple escapes",
			input: `"a\nb\tc\rd`,
			want:  "a\nb\tcd",
		},
		{
			name:  "no escapes",
			input: `"plain text`,
			want:  "plain text",
		},
		{
			name:  "with closing quote",
			input: `"testHello`,
			want:  "testHello",
		},
		{
			name:  "empty quoted",
			input: `""`,
			want:  "",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := lima.DecodeFallbackFunc(testCase.input)
			if got != testCase.want {
				t.Errorf("DecodeFallback(%q) = %q, want %q", testCase.input, got, testCase.want)
			}
		})
	}
}

// ── CommandError.Error Cause+ExitCode==0 ───────────────────────────────────────

func TestCommandError_Error_CauseNoExitCode(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cmdErr := &lima.CommandError{
		Binary:   testLimactlBinary,
		Args:     []string{testSubCommandCreate, "vm"},
		ExitCode: 0,
		Stdout:   "",
		Stderr:   "stderr output",
		Cause:    errExitStatus,
	}

	errStr := cmdErr.Error()

	if !strings.Contains(errStr, "limactl create vm") {
		t.Errorf("Error() = %q, want to contain 'limactl create vm'", errStr)
	}

	if !strings.Contains(errStr, "exit status 1") {
		t.Errorf("Error() = %q, want to contain 'exit status 1' (from Cause)", errStr)
	}

	// Should NOT contain ": exit status 0" since ExitCode is 0
	if strings.Contains(errStr, "exit status 0") {
		t.Error("Error() should not contain 'exit status 0' when ExitCode is 0")
	}
}

// ── CommandError.Details truncation ────────────────────────────────────────────

func TestCommandError_Details_Truncation(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Build more than 20 sanitized lines to trigger truncation
	var stderrBuilder strings.Builder
	for i := range 25 {
		fmt.Fprintf(&stderrBuilder, "time=\"2026-07-27T07:54:14+02:00\" level=info msg=\"line %d\"\n", i)
	}

	cmdErr := &lima.CommandError{
		Binary:   testLimactlBinary,
		Args:     []string{testSubCommandCreate, "vm"},
		ExitCode: 1,
		Stdout:   "",
		Stderr:   stderrBuilder.String(),
		Cause:    errExitStatus,
	}

	details := cmdErr.Details()

	lines := strings.Split(details, "\n")

	if len(lines) > 20 {
		t.Errorf("Details() returned %d lines, want at most 20 (truncated)", len(lines))
	}

	if len(lines) != 20 {
		t.Errorf("Details() returned %d lines, want exactly 20 (truncated)", len(lines))
	}

	// Should contain the last 20 lines (lines 5-24)
	if len(lines) < 20 {
		t.Fatalf("Details() returned %d lines, expected at least 20", len(lines))
	}

	if lines[0] != "line 5" {
		t.Errorf("Details()[0] = %q, want %q (first of last 20)", lines[0], "line 5")
	}

	if lines[19] != "line 24" {
		t.Errorf("Details()[19] = %q, want %q (last line)", lines[19], "line 24")
	}

	// Verify the first 5 lines (0-4) are NOT in the truncated output
	// The truncated output should start at line 5
	for _, msg := range []string{"line 0", "line 1", "line 2", "line 3", "line 4"} {
		found := slices.Contains(lines, msg)

		if found {
			t.Errorf("Details() should NOT contain %q (truncated)", msg)
		}
	}
}

// ── ValidateSocketPath ~ expansion ─────────────────────────────────────────────

func TestValidateSocketPath_HomeExpansion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Get the actual home directory
	_, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir() error = %v", err)
	}

	// Exact "~" expands to the home directory itself — must not panic.
	err = lima.ValidateSocketPathFunc(testInstanceName, "~")
	if err != nil {
		t.Errorf("ValidateSocketPath(~) error = %v, want nil", err)
	}

	// "~/x" expands under the home directory.
	err = lima.ValidateSocketPathFunc(testInstanceName, "~/x")
	if err != nil {
		t.Errorf("ValidateSocketPath(~/x) error = %v, want nil", err)
	}

	// Test with ~ in home path - should expand to actual home dir
	err = lima.ValidateSocketPathFunc(testInstanceName, "~/some/lima/home")

	// The expanded path would be: homeDir + "/some/lima/home" + ...
	// which should be well under 104 chars, so no error expected
	if err != nil {
		t.Errorf("ValidateSocketPath(~ expansion) error = %v, want nil", err)
	}

	// Absolute paths are used as-is — no expansion.
	err = lima.ValidateSocketPathFunc(testInstanceName, "/tmp/lima")
	if err != nil {
		t.Errorf("ValidateSocketPath(absolute) error = %v, want nil", err)
	}

	// Test with ~ that expands to a very long home path scenario
	// Use a long instance name with ~ expansion to trigger the path-too-long branch
	longName := "this-is-a-very-long-instance-name-that-exceeds-reasonable-limits-and-should-fail-validation"

	err = lima.ValidateSocketPathFunc(longName, "~/")
	if err == nil {
		t.Error("ValidateSocketPath(~ expansion with long name) expected error, got nil")
	}

	// "~user" is treated as a literal path — Lima does not expand it. The
	// error message reports the resolved home, so the unexpanded literal
	// appears absolutized (filepath.Join cleans the trailing slash), proving
	// no expansion happened.
	workDir, wdErr := os.Getwd()
	if wdErr != nil {
		t.Fatalf("Getwd() error = %v", wdErr)
	}

	longUserHome := "~user/" + strings.Repeat("segment/", 12)

	err = lima.ValidateSocketPathFunc(longName, longUserHome)
	if err == nil {
		t.Fatal("ValidateSocketPath(~user with long name) expected error, got nil")
	}

	resolvedUserHome := filepath.Join(workDir, longUserHome)
	if !strings.Contains(err.Error(), resolvedUserHome) {
		t.Errorf("ValidateSocketPath(~user) error = %v, want it to contain the resolved literal %q",
			err, resolvedUserHome)
	}
}

// ── ValidateSocketPath >= DefaultUnixPathMax ───────────────────────────────────

func TestValidateSocketPath_EqualToLimit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// DefaultUnixPathMax = 104. Lima measures
	// len(filepath.Join(instDir, LongestSock)) where instDir =
	// filepath.Join(home, name); for canonical paths that equals
	// len(home) + len(name) + 27. The join below mirrors the measurement
	// exactly — helpers.SocketPathExcess shares it.
	//
	// home = "/a/b/c/d/e/f/g/h/i/j/k/l/m/n/o/p/q/r/s/t/u/v/w/x/y/z" (52 chars)
	// name needs to be >= 25 chars to reach 104 (52 + 25 + 27 = 104)
	longHome := "/a/b/c/d/e/f/g/h/i/j/k/l/m/n/o/p/q/r/s/t/u/v/w/x/y/z"
	longName := "this-is-a-very-long-instance-name-that-exceeds" // 46 chars

	err := lima.ValidateSocketPathFunc(longName, longHome)

	sock := lima.DefaultSSHSockSuffix + strings.Repeat("0", lima.DefaultSSHSockRandomLen)
	total := len(filepath.Join(filepath.Join(longHome, longName), sock))

	if total >= lima.DefaultUnixPathMax {
		if err == nil {
			t.Errorf("ValidateSocketPath() expected error for path length %d >= %d, got nil", total, lima.DefaultUnixPathMax)
		}

		if !errors.Is(err, lima.ErrSocketPathTooLong) {
			t.Errorf("ValidateSocketPath() error = %v, want ErrSocketPathTooLong", err)
		}
	} else {
		t.Skipf("Test path total = %d, not >= %d; test not covering the branch", total, lima.DefaultUnixPathMax)
	}
}

// TestValidateSocketPath_ResolvedHomeInError pins that the error reports the
// resolved home, so the displayed path matches the measured total: for a
// symlinked home the literal link path would not add up to the reported
// character count.
func TestValidateSocketPath_ResolvedHomeInError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Build a symlinked home (link → real-home-dir) so the test does not
	// depend on platform layout; Lima resolves the symlink before measuring.
	root := t.TempDir()
	realDir := filepath.Join(root, "real-home-dir")
	link := filepath.Join(root, "link")

	err := os.MkdirAll(realDir, 0o750)
	if err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", realDir, err)
	}

	err = os.Symlink(realDir, link)
	if err != nil {
		t.Fatalf("Symlink(%q, %q) error = %v", link, realDir, err)
	}

	resolved, err := filepath.EvalSymlinks(link)
	if err != nil {
		t.Fatalf("EvalSymlinks(%q) error = %v", link, err)
	}

	// A 60-char name pushes the resolved path over the limit on any
	// platform (temp dirs are at least ~20 chars).
	longName := strings.Repeat("n", 60)

	err = lima.ValidateSocketPathFunc(longName, link)
	if err == nil {
		t.Fatal("ValidateSocketPath(symlinked home, long name) expected error, got nil")
	}

	if !errors.Is(err, lima.ErrSocketPathTooLong) {
		t.Errorf("ValidateSocketPath() error = %v, want ErrSocketPathTooLong", err)
	}

	if !strings.Contains(err.Error(), resolved) {
		t.Errorf("ValidateSocketPath() error = %v, want it to show the resolved home %q", err, resolved)
	}

	if strings.Contains(err.Error(), link) {
		t.Errorf("ValidateSocketPath() error = %v, want it not to show the unresolved link %q", err, link)
	}

	// The reported total matches the resolved measurement.
	sock := lima.DefaultSSHSockSuffix + strings.Repeat("0", lima.DefaultSSHSockRandomLen)
	total := len(filepath.Join(filepath.Join(resolved, longName), sock))

	want := fmt.Sprintf("socket path is %d characters", total)
	if !strings.Contains(err.Error(), want) {
		t.Errorf("ValidateSocketPath() error = %v, want it to contain %q", err, want)
	}
}

// TestDefaultLimaHome pins the default home resolution: ~/.lima from
// os.UserHomeDir, and "" when HOME is unset — the service leaves it unset
// and Lima surfaces its own home-directory error.
//
// Not parallel: uses t.Setenv.
func TestDefaultLimaHome(t *testing.T) {
	helpers.SkipTestUnit(t)

	t.Setenv("HOME", "/lima-home")

	if got := lima.DefaultLimaHomeFunc(); got != "/lima-home/.lima" {
		t.Errorf("defaultLimaHome() with HOME=/lima-home = %q, want %q", got, "/lima-home/.lima")
	}

	t.Setenv("HOME", "")

	if got := lima.DefaultLimaHomeFunc(); got != "" {
		t.Errorf("defaultLimaHome() with HOME unset = %q, want %q", got, "")
	}
}

// ── SortedMap nil ──────────────────────────────────────────────────────────────

func TestSortedMap_Nil(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	result := lima.SortedMapFunc(nil)

	if result != nil {
		t.Errorf("SortedMap(nil) = %v, want nil", result)
	}
}

func TestSortedMap_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	result := lima.SortedMapFunc(map[string]string{})

	if result != nil {
		t.Errorf("SortedMap(empty) = %v, want nil", result)
	}
}

// ── CommandError.Message fallback ──────────────────────────────────────────────

func TestCommandError_Message_NoFatalOrError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cmdErr := &lima.CommandError{
		Binary:   testLimactlBinary,
		Args:     []string{testSubCommandCreate, "vm"},
		ExitCode: 1,
		Stdout:   "",
		Stderr: `time="2026-07-27T07:54:14+02:00" level=info msg="starting instance"
time="2026-07-27T07:54:15+02:00" level=info msg="checking disk"`,
		Cause: errExitStatus,
	}

	msg := cmdErr.Message()

	if msg != "checking disk" {
		t.Errorf("Message() = %q, want last line 'checking disk'", msg)
	}
}

// ── CommandError.Details empty ─────────────────────────────────────────────────

func TestCommandError_Details_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cmdErr := &lima.CommandError{
		Binary:   testLimactlBinary,
		Args:     []string{testSubCommandCreate, "vm"},
		ExitCode: 1,
		Stdout:   "",
		Stderr:   "",
		Cause:    errExitStatus,
	}

	details := cmdErr.Details()

	if details != "" {
		t.Errorf("Details() = %q, want empty string", details)
	}
}
func TestRunWithStdin(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	client := lima.Controller{
		Path:          "echo",
		Environment:   nil,
		NamePrefix:    "",
		VersionParser: testVersionFactory(),
		WaitDelay:     0,
		MinVersion:    nil,
		MaxVersion:    nil,
		Home:          "",
		Transport:     nil,
	}

	out, err := client.RunWithStdin(context.Background(), []string{"hello"}, strings.NewReader(""))
	if err != nil {
		t.Errorf("RunWithStdin() error = %v", err)
	}

	_ = out
}

func TestRunWithStdin_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	client := lima.Controller{
		Path:          "false",
		Environment:   nil,
		NamePrefix:    "",
		VersionParser: testVersionFactory(),
		WaitDelay:     0,
		MinVersion:    nil,
		MaxVersion:    nil,
		Home:          "",
		Transport:     nil,
	}

	_, err := client.RunWithStdin(context.Background(), nil, strings.NewReader("input"))
	if err == nil {
		t.Fatal("RunWithStdin() expected error, got nil")
	}
}

func TestRunWithStdin_StdinContent(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	client := lima.Controller{
		Path:          "cat",
		Environment:   nil,
		NamePrefix:    "",
		VersionParser: testVersionFactory(),
		WaitDelay:     0,
		MinVersion:    nil,
		MaxVersion:    nil,
		Home:          "",
		Transport:     nil,
	}

	input := "test stdin content"

	out, err := client.RunWithStdin(context.Background(), nil, strings.NewReader(input))
	if err != nil {
		t.Fatalf("RunWithStdin() error = %v", err)
	}

	if !strings.Contains(out, input) {
		t.Errorf("RunWithStdin() output = %q, want to contain %q", out, input)
	}
}

func TestRunWithStdin_WithHome(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	client := lima.Controller{
		Path:          "echo",
		Home:          tmpDir,
		Environment:   map[string]string{"CUSTOM_KEY": "custom_value"},
		NamePrefix:    "",
		VersionParser: testVersionFactory(),
		WaitDelay:     0,
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	out, err := client.RunWithStdin(context.Background(), []string{"LIMA_HOME_TEST"}, strings.NewReader(""))
	if err != nil {
		t.Fatalf("RunWithStdin() error = %v", err)
	}

	if !strings.Contains(out, "LIMA_HOME_TEST") {
		t.Errorf("RunWithStdin() output = %q, want to contain %q", out, "LIMA_HOME_TEST")
	}
}

func TestRunWithStdin_NonExistentBinary(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	client := lima.Controller{
		Path:          "nonexistent-binary-that-does-not-exist",
		Home:          t.TempDir(),
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		Environment:   nil,
		VersionParser: testVersionFactory(),
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	_, err := client.RunWithStdin(context.Background(), nil, strings.NewReader(""))
	if err == nil {
		t.Fatal("RunWithStdin() expected error for non-existent binary, got nil")
	}

	if !strings.Contains(err.Error(), "limactl binary not found in PATH") {
		t.Errorf("RunWithStdin() error = %v, want error containing 'limactl binary not found in PATH'", err)
	}
}

func TestRunWithStdin_AbsolutePathNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	client := lima.Controller{
		Path:          "/tmp/nonexistent-binary-tf-lima-test",
		Environment:   nil,
		NamePrefix:    "",
		VersionParser: testVersionFactory(),
		WaitDelay:     0,
		MinVersion:    nil,
		MaxVersion:    nil,
		Home:          "",
		Transport:     nil,
	}

	_, err := client.RunWithStdin(context.Background(), nil, strings.NewReader(""))
	if err == nil {
		t.Fatal("RunWithStdin() expected error for non-existent binary at absolute path, got nil")
	}

	if !strings.Contains(err.Error(), "limactl binary") {
		t.Errorf("RunWithStdin() error = %v, want error containing 'limactl binary'", err)
	}
}

// newTestController creates a Controller configured for fake limactl tests.
// Home is a short fixed value: t.TempDir() paths exceed the UNIX socket path
// budget that validateSocketPath enforces, and the fake binary never reads
// LIMA_HOME, so the home need only be a short string.
func newTestController(t *testing.T, fakeLimactl string) lima.Controller {
	t.Helper()

	return lima.Controller{
		Path:          fakeLimactl,
		Home:          testLimaHome,
		Environment:   nil,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		VersionParser: testVersionFactory(),

		Transport: nil,
	}
}

// ── ResolveSymlink ───────────────────────────────────────────────────────────

// TestResolveSymlink_AbsoluteTarget verifies resolveSymlink returns the
// absolute target of a symlink unchanged.
func TestResolveSymlink_AbsoluteTarget(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	target := filepath.Join(tmpDir, "target")
	symlink := filepath.Join(tmpDir, "link")

	symErr := os.Symlink(target, symlink)
	if symErr != nil {
		t.Fatalf("failed to create symlink: %v", symErr)
	}

	resolved, err := lima.ResolveSymlinkFunc(symlink)
	if err != nil {
		t.Fatalf("ResolveSymlink() error = %v", err)
	}

	if resolved != target {
		t.Errorf("ResolveSymlink() = %q, want %q", resolved, target)
	}
}

// TestResolveSymlink_RelativeTargetNested verifies resolveSymlink joins a
// relative target with the symlink's directory and cleans the result.
func TestResolveSymlink_RelativeTargetNested(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	targetDir := filepath.Join(tmpDir, "target-dir")
	linkDir := filepath.Join(tmpDir, "link-dir")

	for _, dir := range []string{targetDir, linkDir} {
		mkdirErr := os.MkdirAll(dir, 0o750)
		if mkdirErr != nil {
			t.Fatalf("failed to create directory %q: %v", dir, mkdirErr)
		}
	}

	target := filepath.Join(targetDir, "target")

	writeErr := os.WriteFile(target, []byte(testVMName), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to create target file: %v", writeErr)
	}

	symlink := filepath.Join(linkDir, "link")

	symErr := os.Symlink("../target-dir/target", symlink)
	if symErr != nil {
		t.Fatalf("failed to create relative symlink: %v", symErr)
	}

	resolved, err := lima.ResolveSymlinkFunc(symlink)
	if err != nil {
		t.Fatalf("ResolveSymlink() error = %v", err)
	}

	if resolved != target {
		t.Errorf("ResolveSymlink() = %q, want %q", resolved, target)
	}
}

// ── VerifyBinarySafe ─────────────────────────────────────────────────────────

// TestVerifyBinarySafe_Directory verifies a directory is rejected: only
// regular files are safe to execute.
func TestVerifyBinarySafe_Directory(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dir := t.TempDir()

	resolved, err := lima.VerifyBinarySafeFunc(dir)
	if err == nil {
		t.Fatal("VerifyBinarySafe() expected error for directory, got nil")
	}

	if !errors.Is(err, lima.ErrWorldWritableBinary) {
		t.Errorf("VerifyBinarySafe() error = %v, want ErrWorldWritableBinary", err)
	}

	if resolved != dir {
		t.Errorf("VerifyBinarySafe() resolved path = %q, want %q", resolved, dir)
	}
}

// TestVerifyBinarySafe_SymlinkToDirectory verifies a symlink pointing at a
// directory is resolved and then rejected as non-regular.
func TestVerifyBinarySafe_SymlinkToDirectory(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	targetDir := t.TempDir()
	linkDir := t.TempDir()

	symlink := filepath.Join(linkDir, "dir-link")

	symErr := os.Symlink(targetDir, symlink)
	if symErr != nil {
		t.Fatalf("failed to create symlink: %v", symErr)
	}

	resolved, err := lima.VerifyBinarySafeFunc(symlink)
	if err == nil {
		t.Fatal("VerifyBinarySafe() expected error for symlink to directory, got nil")
	}

	if !errors.Is(err, lima.ErrWorldWritableBinary) {
		t.Errorf("VerifyBinarySafe() error = %v, want ErrWorldWritableBinary", err)
	}

	if resolved != targetDir {
		t.Errorf("VerifyBinarySafe() resolved path = %q, want %q", resolved, targetDir)
	}
}
