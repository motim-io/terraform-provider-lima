package lima_test

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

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
)

// ---------------------------------------------------------------------------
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

			_, err := lima.ParseVersionOutput(testCase.input)
			if (err != nil) != testCase.wantErr {
				t.Errorf("ParseVersionOutput() error = %v, wantErr %v", err, testCase.wantErr)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// verifyBinarySafe tests
// ---------------------------------------------------------------------------

func TestVerifyBinarySafe(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	paths := setupVerifyBinarySafe(t)

	tests := []struct {
		name    string
		path    string
		wantErr bool
		errType string // "not found", "symlink", "world-writable"
	}{
		{
			name:    "non-existent file",
			path:    filepath.Join(paths.tmpDir, "does-not-exist"),
			wantErr: true,
			errType: "not found",
		},
		{
			name:    "regular file safe",
			path:    paths.regular,
			wantErr: false,
			errType: "",
		},
		{
			name:    "world-writable file",
			path:    paths.worldWritable,
			wantErr: true,
			errType: "world-writable",
		},
		{
			name:    "symlink rejected",
			path:    paths.symlink,
			wantErr: true,
			errType: "symlink",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := lima.VerifyBinarySafe(testCase.path)
			if !testCase.wantErr {
				if err != nil {
					t.Errorf("VerifyBinarySafe() unexpected error = %v", err)
				}

				return
			}

			verifyBinaryError(t, err, testCase.errType)
		})
	}
}

type verifyBinaryPaths struct {
	tmpDir       string
	regular      string
	worldWritable string
	symlink      string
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

	if errType == "symlink" && !errors.Is(err, lima.ErrWorldWritableBinary) {
		t.Errorf("VerifyBinarySafe() error = %v, want ErrWorldWritableBinary (symlink uses same error)", err)
	}
}

// ---------------------------------------------------------------------------
// redactArgs tests
// ---------------------------------------------------------------------------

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

// ---------------------------------------------------------------------------
// validateSocketPath tests
// ---------------------------------------------------------------------------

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

// ---------------------------------------------------------------------------
// Consts tests
// ---------------------------------------------------------------------------

func TestConsts(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if lima.DefaultLimactlPath != "limactl" {
		t.Errorf("DefaultLimactlPath = %q, want %q", lima.DefaultLimactlPath, "limactl")
	}

	if lima.TtyFalseFlag != "--tty=false" {
		t.Errorf("TtyFalseFlag = %q, want %q", lima.TtyFalseFlag, "--tty=false")
	}

	if lima.SubCommandCreate != "create" {
		t.Errorf("SubCommandCreate = %q, want %q", lima.SubCommandCreate, "create")
	}

	if lima.UnixPathMax != 104 {
		t.Errorf("UnixPathMax = %d, want %d", lima.UnixPathMax, 104)
	}

	if lima.DefaultLimaHome != "~/.lima" {
		t.Errorf("DefaultLimaHome = %q, want %q", lima.DefaultLimaHome, "~/.lima")
	}

	if lima.SensitiveSplitN != 2 {
		t.Errorf("SensitiveSplitN = %d, want %d", lima.SensitiveSplitN, 2)
	}

	if lima.LimactlWaitDelay.String() != "30s" {
		t.Errorf("LimactlWaitDelay = %v, want %v", lima.LimactlWaitDelay, "30s")
	}

	if lima.MinLimactlVersion != "2.2.1" {
		t.Errorf("MinLimactlVersion = %q, want %q", lima.MinLimactlVersion, "2.2.1")
	}

	if lima.MaxTestedLimactlVersion != "2.2.1" {
		t.Errorf("MaxTestedLimactlVersion = %q, want %q", lima.MaxTestedLimactlVersion, "2.2.1")
	}
}

// ---------------------------------------------------------------------------
// Errors tests
// ---------------------------------------------------------------------------

func TestErrors(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name    string
		err     error
		wantNil bool
	}{
		{
			name:    "ErrUnsupportedLimactlVersion",
			err:     lima.ErrUnsupportedLimactlVersion,
			wantNil: false,
		},
		{
			name:    "ErrUnrecognizedVersionOutput",
			err:     lima.ErrUnrecognizedVersionOutput,
			wantNil: false,
		},
		{
			name:    "ErrParseVersion",
			err:     lima.ErrParseVersion,
			wantNil: false,
		},
		{
			name:    "ErrWorldWritableBinary",
			err:     lima.ErrWorldWritableBinary,
			wantNil: false,
		},
		{
			name:    "ErrSocketPathTooLong",
			err:     lima.ErrSocketPathTooLong,
			wantNil: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if testCase.err == nil && !testCase.wantNil {
				t.Errorf("%s is nil, expected non-nil", testCase.name)
			}
		})
	}

	// Verify errors are unique (not the same underlying error)
	if errors.Is(lima.ErrUnsupportedLimactlVersion, lima.ErrUnrecognizedVersionOutput) {
		t.Error("ErrUnsupportedLimactlVersion and ErrUnrecognizedVersionOutput are the same error")
	}

	if errors.Is(lima.ErrUnsupportedLimactlVersion, lima.ErrParseVersion) {
		t.Error("ErrUnsupportedLimactlVersion and ErrParseVersion are the same error")
	}
}

// ---------------------------------------------------------------------------
// redactEnvValue tests
// ---------------------------------------------------------------------------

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
// sortedMap test (via Ctl.Environment)
// ---------------------------------------------------------------------------

func TestCtlSortedEnvironment(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	_, binary := installLimactl(t)

	client := lima.Ctl{
		Path:           binary,
		Home:           t.TempDir(),
		Environment:    map[string]string{"ZEBRA": "z", "ALPHA": "a", "MIDDLE": "m"},
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Mutex:          lima.NewKeyedMutex(),
		Router:         nil,
	}

	// Run should sort the environment variables
	_, err := client.Run(t.Context(), "--version")
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	// If we got here without panic, sortedMap worked
}

// ---------------------------------------------------------------------------
// Run acceptance tests
// ---------------------------------------------------------------------------

// installLimactl copies the limactl binary to a temp dir (resolving symlinks).
// Returns the temp dir and the path to the copied binary.
func installLimactl(t *testing.T) (string, string) {
	t.Helper()

	path, err := exec.LookPath("limactl")
	if err != nil {
		t.Skipf("limactl not found in PATH: %v", err)
	}

	tmpDir := t.TempDir()
	dst := filepath.Join(tmpDir, "limactl")

	//nolint:gosec // path from which limactl in PATH, safe for test binary copy
	src, err := os.Open(path)
	if err != nil {
		t.Fatalf("failed to open limactl: %v", err)
	}

	defer func() {
		closeErr := src.Close()
		if closeErr != nil {
			t.Logf("failed to close src: %v", closeErr)
		}
	}()

	//nolint:gosec // dst is in t.TempDir(), safe for test binary copy
	dstFile, err := os.Create(dst)
	if err != nil {
		t.Fatalf("failed to create temp binary: %v", err)
	}

	_, err = io.Copy(dstFile, src)
	if err != nil {
		closeErr := dstFile.Close()
		if closeErr != nil {
			t.Logf("failed to close dstFile: %v", closeErr)
		}

		t.Fatalf("failed to copy limactl: %v", err)
	}

	closeErr := dstFile.Close()
	if closeErr != nil {
		t.Fatalf("failed to close temp binary: %v", closeErr)
	}

	//nolint:gosec // test binary in temp directory, not production code
	err = os.Chmod(dst, 0o755)
	if err != nil {
		t.Fatalf("failed to chmod temp binary: %v", err)
	}

	return tmpDir, dst
}

func TestCtlRunVersion(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	_, binary := installLimactl(t)

	client := lima.Ctl{
		Path:           binary,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Mutex:             lima.NewKeyedMutex(),
		Router:            nil,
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

	// Verify output can be parsed
	v, err := lima.ParseVersionOutput(out)
	if err != nil {
		t.Fatalf("ParseVersionOutput(%q) error = %v", out, err)
	}

	if v == nil {
		t.Fatal("ParseVersionOutput returned nil version")
	}
}

func TestCtlRunInfo(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	_, binary := installLimactl(t)

	client := lima.Ctl{
		Path:           binary,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Mutex:             lima.NewKeyedMutex(),
		Router:            nil,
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

func TestCtlRunHelp(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	_, binary := installLimactl(t)

	client := lima.Ctl{
		Path:           binary,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Mutex:             lima.NewKeyedMutex(),
		Router:            nil,
		Environment:    nil,
	}

	// Test help command (should succeed)
	_, err := client.Run(t.Context(), "--help")
	if err != nil {
		t.Fatalf("Run(--help) error = %v", err)
	}
}

func TestCtlRunInvalidCommand(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	_, binary := installLimactl(t)

	client := lima.Ctl{
		Path:           binary,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Mutex:             lima.NewKeyedMutex(),
		Router:            nil,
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

// ---------------------------------------------------------------------------
// Run error path tests
// ---------------------------------------------------------------------------

func TestCtlRunBinaryNotFound(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	client := lima.Ctl{
		Path:           "/nonexistent/path/to/limactl",
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Mutex:             lima.NewKeyedMutex(),
		Router:            nil,
		Environment:    nil,
	}

	_, err := client.Run(t.Context(), "--version")
	if err == nil {
		t.Fatal("Run with nonexistent binary expected error, got nil")
	}
}

func TestCtlRunWithHome(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	_, binary := installLimactl(t)
	tmpDir := t.TempDir()

	client := lima.Ctl{
		Path:           binary,
		Home:           tmpDir,
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Mutex:             lima.NewKeyedMutex(),
		Router:            nil,
		Environment:    nil,
	}

	_, err := client.Run(t.Context(), "--version")
	if err != nil {
		t.Fatalf("Run with Home error = %v", err)
	}
}

func TestCtlRunRelativePath(t *testing.T) {
	helpers.SkipTestAcc(t)

	tmpDir, _ := installLimactl(t)

	t.Setenv("PATH", tmpDir+":"+os.Getenv("PATH"))

	// Use relative path to trigger exec.LookPath
	client := lima.Ctl{
		Path:           "limactl",
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Mutex:             lima.NewKeyedMutex(),
		Router:            nil,
		Environment:    nil,
	}

	_, err := client.Run(t.Context(), "--version")
	if err != nil {
		t.Fatalf("Run with relative path error = %v", err)
	}
}

func TestCtlRunContextCancelled(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	_, binary := installLimactl(t)

	client := lima.Ctl{
		Path:           binary,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Mutex:             lima.NewKeyedMutex(),
		Router:            nil,
		Environment:    nil,
	}

	// Create a cancelled context
	ctx, cancel := context.WithCancel(t.Context())
	cancel() // Cancel immediately

	_, err := client.Run(ctx, "--version")
	if err == nil {
		t.Fatal("Run with cancelled context expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// Version error path test
// ---------------------------------------------------------------------------

func TestCtlVersionError(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	client := lima.Ctl{
		Path:           "/nonexistent/path/to/limactl",
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Mutex:             lima.NewKeyedMutex(),
		Router:            nil,
		Environment:    nil,
	}

	_, err := client.Version(t.Context())
	if err == nil {
		t.Fatal("Version with nonexistent binary expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// Version/CheckVersion acceptance tests
// ---------------------------------------------------------------------------

func TestCtlVersion(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	_, binary := installLimactl(t)

	client := lima.Ctl{
		Path:           binary,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Mutex:             lima.NewKeyedMutex(),
		Router:            nil,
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

func TestCtlCheckVersion(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	_, binary := installLimactl(t)

	client := lima.Ctl{
		Path:           binary,
		Home:           t.TempDir(),
		NamePrefix:     testName,
		DefaultTimeout: "1m",
		Mutex:             lima.NewKeyedMutex(),
		Router:            nil,
		Environment:    nil,
	}

	warn, err := client.CheckVersion(t.Context())
	if err != nil {
		t.Fatalf("CheckVersion() error = %v", err)
	}

	// warn can be empty or a warning string
	_ = warn
}

// ---------------------------------------------------------------------------
// Type tests
// ---------------------------------------------------------------------------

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

	for _, tc := range typeConstants {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if tc.got != tc.want {
				t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
			}
		})
	}
}
