package lima_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

const (
	//nolint:gosec // test constant for redacted token strings, not real credentials
	testRedactedToken = "--token=(redacted)"
	testInstanceName  = "my-instance"
	testCPUSFlag      = "--cpus"
	testMemoryFlag    = "--memory"
	testName          = "test"
	archX86_64        = "x86_64"
	testMinVersion    = "2.2.1"
	cmdCreate         = "create"
	limactl           = "limactl"
)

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

			_, err := lima.ParseVersionOutput(abi.GoVersion{}, testCase.input)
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

			resolvedPath, err := lima.VerifyBinarySafe(testCase.path)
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

	writeErr := os.WriteFile(target, []byte(testName), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to create target file: %v", writeErr)
	}

	symlink := filepath.Join(tmpDir, "symlink")

	symErr := os.Symlink(target, symlink)
	if symErr != nil {
		t.Fatalf("failed to create symlink: %v", symErr)
	}

	// Make the symlink itself world-writable
	//nolint:gosec // test intentionally creates world-writable symlink to verify error handling
	chmodErr := os.Chmod(symlink, 0o777)
	if chmodErr != nil {
		t.Fatalf("failed to chmod symlink: %v", chmodErr)
	}

	_, err := lima.VerifyBinarySafe(symlink)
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

	target := filepath.Join(tmpDir, "target")

	writeErr := os.WriteFile(target, []byte(testName), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to create target file: %v", writeErr)
	}

	symlink := filepath.Join(tmpDir, "symlink")

	// Create symlink with RELATIVE target to cover the relative branch in resolveSymlink
	symErr := os.Symlink("target", symlink)
	if symErr != nil {
		t.Fatalf("failed to create relative symlink: %v", symErr)
	}

	resolved, err := lima.VerifyBinarySafe(symlink)
	if err != nil {
		t.Fatalf("VerifyBinarySafe() error = %v", err)
	}

	if resolved != target {
		t.Errorf("VerifyBinarySafe() resolved path = %q, want %q", resolved, target)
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

	regular := filepath.Join(tmpDir, "regular")

	writeErr := os.WriteFile(regular, []byte(testName), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to create regular file: %v", writeErr)
	}

	worldWritable := filepath.Join(tmpDir, "world-writable")

	writeErr = os.WriteFile(worldWritable, []byte(testName), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to create world-writable file: %v", writeErr)
	}

	//nolint:gosec // test intentionally creates world-writable file to verify error handling
	chmodErr := os.Chmod(worldWritable, 0o666)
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
			want:  []string{testRedactedToken},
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
			want:  []string{testRedactedToken},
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

			got := lima.RedactArgs(testCase.input)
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
			instanceName: testName,
			home:         "/this/is/a/very/very/very/very/very/very/very/very/very/very/very/very/long/path",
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

			err := lima.ValidateSocketPath(testCase.instanceName, testCase.home)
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
		{"TtyFalseFlag", lima.TtyFalseFlag, "--tty=false"},
		{"SubCommandCreate", lima.SubCommandCreate, cmdCreate},
		{"UnixPathMax", strconv.Itoa(lima.UnixPathMax), "104"},
		{"SensitiveSplitN", strconv.Itoa(lima.SensitiveSplitN), "2"},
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
			err:  lima.UnsupportedLimactlVersionError("1.0.0", "2.2.1"),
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

			got := lima.RedactEnvValue(testCase.key)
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
		Path:           fakeLimactl,
		Home:           t.TempDir(),
		Environment:    map[string]string{"ZEBRA": "z", "ALPHA": "a", "MIDDLE": "m"},
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
	}

	// sortedMap must produce deterministic output regardless of Go map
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

// createFakeLimactl creates a fake limactl script in tmpDir that outputs the given version string.
// The script responds to "--version" with the provided output and succeeds for all other commands.
// The versionOutput parameter allows reuse for BelowMinimum/AboveMaximum/VersionError tests.
func createFakeLimactl(t *testing.T, tmpDir, versionOutput string) string {
	t.Helper()

	binary := filepath.Join(tmpDir, "limactl")
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then
	echo "` + versionOutput + `"
else
	exit 0
fi
`
	//nolint:gosec // test executable script with execute permissions
	writeErr := os.WriteFile(binary, []byte(script), 0o755)
	if writeErr != nil {
		t.Fatalf("failed to create fake limactl: %v", writeErr)
	}

	return binary
}

// createFailingFakeLimactl creates a fake limactl script that always exits with status 1.
func createFailingFakeLimactl(t *testing.T, tmpDir string) string {
	t.Helper()

	binary := filepath.Join(tmpDir, "limactl")
	script := `#!/bin/sh
exit 1
`
	//nolint:gosec // test executable script with execute permissions
	writeErr := os.WriteFile(binary, []byte(script), 0o755)
	if writeErr != nil {
		t.Fatalf("failed to create fake limactl: %v", writeErr)
	}

	return binary
}

func TestControllerRunVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := createFakeLimactl(t, tmpDir, "limactl version 2.2.1\n")

	client := lima.Controller{
		Path:           fakeLimactl,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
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
	ver, err := lima.ParseVersionOutput(abi.GoVersion{}, out)
	if err != nil {
		t.Fatalf("ParseVersionOutput(%q) error = %v", out, err)
	}

	if ver == nil {
		t.Fatal("ParseVersionOutput returned nil version")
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
		Path:           path,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
	}

	// Test info command
	out, err := client.Run(t.Context(), "info")
	if err != nil {
		t.Fatalf("Run(info) error = %v", err)
	}

	if out == "" {
		t.Fatal("Run(info) returned empty output")
	}
}

func TestControllerRunHelp(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Create a fake that responds to --help with a help message.
	fakeHelpBin := filepath.Join(tmpDir, "limactl")
	fakeHelpScript := `#!/bin/sh
if [ "$1" = "--version" ]; then
	echo "limactl version 2.2.1"
elif [ "$1" = "--help" ]; then
	echo "Usage: limactl [command]"
else
	exit 0
fi
`
	//nolint:gosec // test executable script with execute permissions
	writeErr := os.WriteFile(fakeHelpBin, []byte(fakeHelpScript), 0o755)
	if writeErr != nil {
		t.Fatalf("failed to create fake help script: %v", writeErr)
	}

	client := lima.Controller{
		Path:           fakeHelpBin,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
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
		Path:           fakeLimactl,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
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
		Path:           "nonexistent-limactl-binary",
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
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
		Path:           fakeLimactl,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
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
		Path:           limactl,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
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
	fakeLimactl := filepath.Join(tmpDir, "limactl")

	// Create a fake limactl that blocks (sleep) so context cancellation is detected.
	fakeScript := `#!/bin/sh
if [ "$1" = "--version" ]; then
	echo "limactl version 2.2.1"
else
	exec sleep 3600
fi
`
	//nolint:gosec // test executable script with execute permissions
	writeErr := os.WriteFile(fakeLimactl, []byte(fakeScript), 0o755)
	if writeErr != nil {
		t.Fatalf("failed to create fake limactl: %v", writeErr)
	}

	client := lima.Controller{
		Path:           fakeLimactl,
		Home:           tmpDir,
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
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
		Path:           "/nonexistent/path/to/limactl",
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		VersionParser:  abi.GoVersion{},
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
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
		Path:           fakeLimactl,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		VersionParser:  abi.GoVersion{},
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
	}

	v, err := client.Version(t.Context())
	if err != nil {
		t.Fatalf("Version() error = %v", err)
	}

	if v == nil {
		t.Fatal("Version() returned nil")
	}
}

func TestControllerCheckVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := createFakeLimactl(t, tmpDir, "limactl version 2.2.1\n")

	client := lima.Controller{
		Path:           fakeLimactl,
		Home:           tmpDir,
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		VersionParser:  abi.GoVersion{},
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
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
		Path:           fakeLimactl,
		Home:           tmpDir,
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		VersionParser:  abi.GoVersion{},
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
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
		Path:           fakeLimactl,
		Home:           tmpDir,
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		VersionParser:  abi.GoVersion{},
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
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
	fakeLimactl := filepath.Join(tmpDir, "limactl")

	// Create a fake limactl that errors on --version
	fakeScript := `#!/bin/sh
if [ "$1" = "--version" ]; then
	echo "error" >&2
	exit 1
fi
`
	//nolint:gosec // test executable script with execute permissions
	writeErr := os.WriteFile(fakeLimactl, []byte(fakeScript), 0o755)
	if writeErr != nil {
		t.Fatalf("failed to create fake limactl: %v", writeErr)
	}

	client := lima.Controller{
		Path:           fakeLimactl,
		Home:           tmpDir,
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Lock:           lima.NewKeyedLock(),
		Router:         nil,
		VersionParser:  abi.GoVersion{},
		WaitDelay:      30 * time.Second,
		MinVersion:     testMinVersion,
		MaxVersion:     testMinVersion,
		StartTimeout:   5 * time.Minute,
		Environment:    nil,
	}

	_, err := client.CheckVersion(t.Context())
	if err == nil {
		t.Fatal("CheckVersion() expected error when Version() fails, got nil")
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
		{"ArchX86_64", string(lima.ArchX86_64), archX86_64},
		{"ArchAARCH64", string(lima.ArchAARCH64), "aarch64"},
		{"InstanceTypeQEMU", string(lima.InstanceTypeQEMU), "qemu"},
		{"InstanceTypeVZ", string(lima.InstanceTypeVZ), "vz"},
		{"DiskFormatQcow2", string(lima.DiskFormatQcow2), "qcow2"},
		{"DiskFormatRaw", string(lima.DiskFormatRaw), "raw"},
		{"MountTypeReverseSSHFS", string(lima.MountTypeReverseSSHFS), "reverse-sshfs"},
		{"MountTypeVirtioFS", string(lima.MountTypeVirtioFS), "virtiofs"},
		{"ContainerdUser", string(lima.ContainerdUser), "user"},
		{"ContainerdNone", string(lima.ContainerdNone), "none"},
		{"NetworkVZNA", string(lima.NetworkVZNA), "vzNAT"},
		{"NetworkShared", string(lima.NetworkShared), "lima:shared"},
		{"NetworkModeCreateUserV2", string(lima.NetworkModeCreateUserV2), "user-v2"},
		{"NetworkModeCreateShared", string(lima.NetworkModeCreateShared), "shared"},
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

const hello = "hello"

const helloWorld = "hello world"

var errExit = errors.New("exit")

func TestBuildCommandError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	err := lima.BuildCommandError(t.Context(), "limactl", []string{cmdCreate, "vm"}, "", "error happened", errExit)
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

	err := lima.BuildCommandError(ctx, "limactl", []string{cmdCreate}, "", "", nil)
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
1.23 GiB / 4.00 GiB [====>-----] 30.00%
raw line without format`

	lines := lima.SanitizeStderrLines(input)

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
			want:  helloWorld,
		},
		{
			name:  "unquoted string",
			input: `hello world`,
			want:  helloWorld,
		},
		{
			name:  "quoted with escape",
			input: `"hello\nworld"`,
			want:  "hello\nworld",
		},
	}

	for _, testCase := range tests {
		got := lima.UnquoteMessage(testCase.input)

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

	result := lima.DecodeFallback(input)

	if result == "" {
		t.Error("DecodeFallback() returned empty string")
	}
}

// ── HasCommandErrorReason ────────────────────────────────────────────────────

func TestHasCommandErrorReason(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cmdErr := &lima.CommandError{
		Binary:   limactl,
		Args:     []string{"disk", cmdCreate},
		ExitCode: -1,
		Stdout:   "",
		Stderr:   `time="2026-07-27T07:54:14+02:00" level=fatal msg="disk already exists"`,
		Cause:    nil,
	}

	if !lima.HasCommandErrorReason(cmdErr, "already exists") {
		t.Error("HasCommandErrorReason() should return true for matching reason")
	}

	if lima.HasCommandErrorReason(cmdErr, "not found") {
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

	result := lima.SortedMap(input)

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
			message: hello,
			want:    hello,
		},
		{
			name:    "info level",
			level:   "info",
			message: hello,
			want:    hello,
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

var errExitStatus = errors.New("exit status 1")
var errOriginal = errors.New("original error")

// ── CommandError.Details ─────────────────────────────────────────────────────

func TestCommandErrorDetails(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cmdErr := &lima.CommandError{
		Binary:   limactl,
		Args:     []string{"create", "vm"},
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
		Binary:   limactl,
		Args:     []string{"create", "vm"},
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
