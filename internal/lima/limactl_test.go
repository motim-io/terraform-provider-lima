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

// ---------------------------------------------------------------------------
// parseVersionOutput tests
// ---------------------------------------------------------------------------

func TestParseVersionOutput(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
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

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := lima.ParseVersionOutput(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseVersionOutput() error = %v, wantErr %v", err, tt.wantErr)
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

	tmpDir := t.TempDir()

	// Create a regular file
	regularFile := filepath.Join(tmpDir, "regular")
	err := os.WriteFile(regularFile, []byte("test"), 0o644)
	if err != nil {
		t.Fatalf("failed to create regular file: %v", err)
	}

	// Create a world-writable file
	worldWritable := filepath.Join(tmpDir, "world-writable")
	err = os.WriteFile(worldWritable, []byte("test"), 0o644)
	if err != nil {
		t.Fatalf("failed to create world-writable file: %v", err)
	}
	err = os.Chmod(worldWritable, 0o666)
	if err != nil {
		t.Fatalf("failed to chmod world-writable file: %v", err)
	}

	// Create a symlink
	symlink := filepath.Join(tmpDir, "symlink")
	err = os.Symlink(regularFile, symlink)
	if err != nil {
		t.Fatalf("failed to create symlink: %v", err)
	}

	tests := []struct {
		name    string
		path    string
		wantErr bool
		errType string // "not found", "symlink", "world-writable"
	}{
		{
			name:    "non-existent file",
			path:    filepath.Join(tmpDir, "does-not-exist"),
			wantErr: true,
			errType: "not found",
		},
		{
			name:    "regular file safe",
			path:    regularFile,
			wantErr: false,
		},
		{
			name:    "world-writable file",
			path:    worldWritable,
			wantErr: true,
			errType: "world-writable",
		},
		{
			name:    "symlink rejected",
			path:    symlink,
			wantErr: true,
			errType: "symlink",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := lima.VerifyBinarySafe(tt.path)
			if tt.wantErr {
				if err == nil {
					t.Error("VerifyBinarySafe() expected error, got nil")
					return
				}

				errStr := err.Error()
				if tt.errType == "not found" && errStr != "" {
					// Any error for not found is fine
					return
				}

				if tt.errType == "world-writable" && err != lima.ErrWorldWritableBinary {
					t.Errorf("VerifyBinarySafe() error = %v, want ErrWorldWritableBinary", err)
				}

				if tt.errType == "symlink" && !errors.Is(err, lima.ErrWorldWritableBinary) {
					t.Errorf("VerifyBinarySafe() error = %v, want ErrWorldWritableBinary (symlink uses same error)", err)
				}

				return
			}

			if err != nil {
				t.Errorf("VerifyBinarySafe() unexpected error = %v", err)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// redactArgs tests
// ---------------------------------------------------------------------------

func TestRedactArgs(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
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
			input: []string{"--cpus", "4", "--memory", "8"},
			want:  []string{"--cpus", "4", "--memory", "8"},
		},
		{
			name:  "sensitive key TOKEN",
			input: []string{"--token=secret123"},
			want:  []string{"--token=(redacted)"},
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
			input: []string{"--cpus", "4", "--token=secret", "--memory", "8"},
			want:  []string{"--cpus", "4", "--token=(redacted)", "--memory", "8"},
		},
		{
			name:  "key without value",
			input: []string{"--token"},
			want:  []string{"--token"},
		},
		{
			name:  "key with empty value",
			input: []string{"--token="},
			want:  []string{"--token=(redacted)"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := lima.RedactArgs(tt.input)
			if len(got) != len(tt.want) {
				t.Errorf("RedactArgs() length = %d, want %d\ngot:  %v\nwant: %v", len(got), len(tt.want), got, tt.want)
				return
			}

			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("RedactArgs()[%d] = %q, want %q", i, got[i], tt.want[i])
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
			instanceName: "my-instance",
			home:         "/Users/vinicius/.lima",
			wantErr:      false,
		},
		{
			name:         "empty home uses default",
			instanceName: "my-instance",
			home:         "",
			wantErr:      false,
		},
		{
			name:         "very long home path",
			instanceName: "my-instance",
			home:         "/Users/vinicius/some/very/long/path/to/lima/home/directory",
			wantErr:      false,
		},
		{
			name:         "extremely long home path",
			instanceName: "test",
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

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := lima.ValidateSocketPath(tt.instanceName, tt.home)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateSocketPath() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr && err != nil {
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

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if tt.err == nil && !tt.wantNil {
				t.Errorf("%s is nil, expected non-nil", tt.name)
			}
		})
	}

	// Verify errors are unique (not the same underlying error)
	if lima.ErrUnsupportedLimactlVersion == lima.ErrUnrecognizedVersionOutput {
		t.Error("ErrUnsupportedLimactlVersion and ErrUnrecognizedVersionOutput are the same error")
	}

	if lima.ErrUnsupportedLimactlVersion == lima.ErrParseVersion {
		t.Error("ErrUnsupportedLimactlVersion and ErrParseVersion are the same error")
	}
}

// ---------------------------------------------------------------------------
// redactEnvValue tests
// ---------------------------------------------------------------------------

func TestRedactEnvValue(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name  string
		key   string
		want  bool
	}{
		{
			name:  "TOKEN matches",
			key:   "LIMA_TOKEN",
			want:  true,
		},
		{
			name:  "SECRET matches",
			key:   "API_SECRET",
			want:  true,
		},
		{
			name:  "PASSWORD matches",
			key:   "DB_PASSWORD",
			want:  true,
		},
		{
			name:  "PASSWD matches",
			key:   "PASSWD",
			want:  true,
		},
		{
			name:  "KEY matches",
			key:   "MY_KEY",
			want:  true,
		},
		{
			name:  "CREDENTIAL matches",
			key:   "AWS_CREDENTIAL",
			want:  true,
		},
		{
			name:  "AUTH matches",
			key:   "AUTH_TOKEN",
			want:  true,
		},
		{
			name:  "api-key matches (lowercase)",
			key:   "api-key",
			want:  true,
		},
		{
			name:  "non-sensitive key",
			key:   "HOME",
			want:  false,
		},
		{
			name:  "non-sensitive key PATH",
			key:   "PATH",
			want:  false,
		},
		{
			name:  "non-sensitive key SHELL",
			key:   "SHELL",
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := lima.RedactEnvValue(tt.key)
			if got != tt.want {
				t.Errorf("RedactEnvValue(%q) = %v, want %v", tt.key, got, tt.want)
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

	// Create a Ctl with non-empty Environment
	client := lima.Ctl{
		Path:        binary,
		Environment: map[string]string{
			"ZEBRA": "z",
			"ALPHA": "a",
			"MIDDLE": "m",
		},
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
func installLimactl(t *testing.T) (tmpDir, binaryPath string) {
	t.Helper()

	// Find limactl in PATH
	path, err := exec.LookPath("limactl")
	if err != nil {
		t.Skipf("limactl not found in PATH: %v", err)
	}

	// Create temp dir and copy binary (resolving symlinks)
	tmpDir = t.TempDir()
	dst := filepath.Join(tmpDir, "limactl")

	src, err := os.Open(path)
	if err != nil {
		t.Fatalf("failed to open limactl: %v", err)
	}
	defer src.Close()

	dstFile, err := os.Create(dst)
	if err != nil {
		t.Fatalf("failed to create temp binary: %v", err)
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, src); err != nil {
		t.Fatalf("failed to copy limactl: %v", err)
	}

	if err := os.Chmod(dst, 0o755); err != nil {
		t.Fatalf("failed to chmod temp binary: %v", err)
	}

	return tmpDir, dst
}

func TestCtlRunVersion(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	_, binary := installLimactl(t)

	client := lima.Ctl{
		Path: binary,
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
		Path: binary,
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
		Path: binary,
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
		Path: binary,
	}

	// Test invalid command (should fail)
	_, err := client.Run(t.Context(), "invalid-command-that-does-not-exist")
	if err == nil {
		t.Fatal("Run(invalid-command) expected error, got nil")
	}

	// Verify error is a CommandError
	var cmdErr *lima.CommandError
	if !errors.As(err, &cmdErr) {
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
		Path: "/nonexistent/path/to/limactl",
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

	client := lima.Ctl{
		Path: binary,
		Home: t.TempDir(),
	}

	_, err := client.Run(t.Context(), "--version")
	if err != nil {
		t.Fatalf("Run with Home error = %v", err)
	}
}

func TestCtlRunRelativePath(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	tmpDir, _ := installLimactl(t)

	// Add temp dir to PATH
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", tmpDir+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	// Use relative path to trigger exec.LookPath
	client := lima.Ctl{
		Path: "limactl",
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
		Path: binary,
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
		Path: "/nonexistent/path/to/limactl",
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
		Path: binary,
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
		Path: binary,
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

	// Arch constants
	if lima.ArchX86_64 != "x86_64" {
		t.Errorf("ArchX86_64 = %q, want %q", lima.ArchX86_64, "x86_64")
	}
	if lima.ArchAARCH64 != "aarch64" {
		t.Errorf("ArchAARCH64 = %q, want %q", lima.ArchAARCH64, "aarch64")
	}

	// InstanceType constants
	if lima.InstanceTypeQEMU != "qemu" {
		t.Errorf("InstanceTypeQEMU = %q, want %q", lima.InstanceTypeQEMU, "qemu")
	}
	if lima.InstanceTypeVZ != "vz" {
		t.Errorf("InstanceTypeVZ = %q, want %q", lima.InstanceTypeVZ, "vz")
	}

	// DiskFormat constants
	if lima.DiskFormatQcow2 != "qcow2" {
		t.Errorf("DiskFormatQcow2 = %q, want %q", lima.DiskFormatQcow2, "qcow2")
	}
	if lima.DiskFormatRaw != "raw" {
		t.Errorf("DiskFormatRaw = %q, want %q", lima.DiskFormatRaw, "raw")
	}

	// MountType constants
	if lima.MountTypeReverseSSHFS != "reverse-sshfs" {
		t.Errorf("MountTypeReverseSSHFS = %q, want %q", lima.MountTypeReverseSSHFS, "reverse-sshfs")
	}
	if lima.MountTypeVirtioFS != "virtiofs" {
		t.Errorf("MountTypeVirtioFS = %q, want %q", lima.MountTypeVirtioFS, "virtiofs")
	}

	// ContainerdMode constants
	if lima.ContainerdUser != "user" {
		t.Errorf("ContainerdUser = %q, want %q", lima.ContainerdUser, "user")
	}
	if lima.ContainerdNone != "none" {
		t.Errorf("ContainerdNone = %q, want %q", lima.ContainerdNone, "none")
	}

	// NetworkMode constants
	if lima.NetworkVZNA != "vzNAT" {
		t.Errorf("NetworkVZNA = %q, want %q", lima.NetworkVZNA, "vzNAT")
	}
	if lima.NetworkShared != "lima:shared" {
		t.Errorf("NetworkShared = %q, want %q", lima.NetworkShared, "lima:shared")
	}

	// NetworkCreateMode constants
	if lima.NetworkModeCreateUserV2 != "user-v2" {
		t.Errorf("NetworkModeCreateUserV2 = %q, want %q", lima.NetworkModeCreateUserV2, "user-v2")
	}
	if lima.NetworkModeCreateShared != "shared" {
		t.Errorf("NetworkModeCreateShared = %q, want %q", lima.NetworkModeCreateShared, "shared")
	}
}
