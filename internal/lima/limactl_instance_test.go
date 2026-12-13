package lima_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// ── CreateInstance ───────────────────────────────────────────────────────────

func TestCreateInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testSubCommandCreate: "instance created",
	})

	client := newTestController(t, fakeLimactl)

	resolved := &lima.ResolvedConfig{
		ConfigHash: "",
		YAML: []byte("cpus: 2\nmemory: 4GiB\nimages:\n" +
			"  - location: https://example.com/image.qcow2\n" +
			"    arch: x86_64\n" +
			"    digest: sha256:abc123\n"),
		OverrideFlags:  nil,
		SetExpressions: nil,
	}

	err := client.CreateInstance(t.Context(), "test-instance", resolved)
	if err != nil {
		t.Fatalf("CreateInstance() error = %v", err)
	}
}

func TestCreateInstance_NoConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testSubCommandCreate: "instance created",
	})

	client := newTestController(t, fakeLimactl)

	err := client.CreateInstance(t.Context(), "test-instance", nil)
	if err == nil {
		t.Fatal("CreateInstance() expected error for nil config, got nil")
	}

	if !errors.Is(err, lima.ErrCreateInstanceRequiresConfig) {
		t.Errorf("CreateInstance() error = %v, want ErrCreateInstanceRequiresConfig", err)
	}
}

func TestCreateInstance_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := newTestController(t, fakeLimactl)

	resolved := &lima.ResolvedConfig{
		ConfigHash:     "",
		YAML:           []byte("config"),
		OverrideFlags:  nil,
		SetExpressions: nil,
	}

	err := client.CreateInstance(t.Context(), "test-instance", resolved)
	if err == nil {
		t.Fatal("CreateInstance() expected error for failing limactl, got nil")
	}
}

// TestCreateInstance_InUseSentinel verifies CreateInstance wraps a
// disk-in-use refusal with ErrDiskInUse so consumers match it via errors.Is,
// and keeps the underlying CommandError matchable through the dual-%w wrap.
func TestCreateInstance_InUseSentinel(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
		"echo 'time=\"2026-12-09T10:00:00Z\" level=fatal msg=\"in use by instance `other`\"' >&2\nexit 1\n")

	client := newTestController(t, fake)

	resolved := &lima.ResolvedConfig{
		ConfigHash: "",
		YAML: []byte("cpus: 2\nimages:\n" +
			"  - location: https://example.com/image.qcow2\n" +
			"    arch: x86_64\n" +
			"    digest: sha256:abc123\n"),
		OverrideFlags:  nil,
		SetExpressions: nil,
	}

	err := client.CreateInstance(t.Context(), "test-instance", resolved)
	if err == nil {
		t.Fatal("CreateInstance() expected error, got nil")
	}

	if !errors.Is(err, lima.ErrDiskInUse) {
		t.Errorf("CreateInstance() error = %v, want ErrDiskInUse", err)
	}

	if _, ok := errors.AsType[*lima.CommandError](err); !ok {
		t.Errorf("CreateInstance() error = %v, want the underlying CommandError still matchable", err)
	}
}

// newCollisionConfig returns a resolved config that passes validateYAMLConfig
// (non-empty with images) so the create-collision tests reach the limactl
// invocation.
func newCollisionConfig() *lima.ResolvedConfig {
	return &lima.ResolvedConfig{
		ConfigHash: "",
		YAML: []byte("cpus: 2\nimages:\n" +
			"  - location: https://example.com/image.qcow2\n" +
			"    arch: x86_64\n" +
			"    digest: sha256:abc123\n"),
		OverrideFlags:  nil,
		SetExpressions: nil,
	}
}

// TestCreateInstance_CollisionSentinel verifies CreateInstance wraps the
// limactl name collision with ErrInstanceExists so consumers match it via
// errors.Is, keeps the underlying CommandError matchable through the dual-%w
// wrap, and leaves unrelated failures unwrapped.
func TestCreateInstance_CollisionSentinel(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("collision wraps ErrInstanceExists", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
			"echo 'time=\"2026-12-09T10:00:00Z\" level=fatal msg=\"instance `x` already exists\"' >&2\nexit 1\n")

		client := newTestController(t, fake)

		err := client.CreateInstance(t.Context(), "test-instance", newCollisionConfig())
		if err == nil {
			t.Fatal("CreateInstance() expected error, got nil")
		}

		if !errors.Is(err, lima.ErrInstanceExists) {
			t.Errorf("CreateInstance() error = %v, want ErrInstanceExists", err)
		}

		if _, ok := errors.AsType[*lima.CommandError](err); !ok {
			t.Errorf("CreateInstance() error = %v, want the underlying CommandError still matchable", err)
		}
	})

	t.Run("unrelated failure stays unwrapped", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFailingCommand(t, tmpDir, "limactl")

		client := newTestController(t, fake)

		err := client.CreateInstance(t.Context(), "test-instance", newCollisionConfig())
		if err == nil {
			t.Fatal("CreateInstance() expected error, got nil")
		}

		if errors.Is(err, lima.ErrInstanceExists) {
			t.Errorf("CreateInstance() error = %v, want no ErrInstanceExists", err)
		}
	})
}

// TestCreateInstance_SocketPathTooLong verifies CreateInstance fails fast with
// an actionable ErrSocketPathTooLong when the instance name and LIMA_HOME
// would push the SSH socket path past UNIX_PATH_MAX. The check runs before any
// limactl command, so no fake binary or resolved config is needed (the binary
// path is a non-existent placeholder: it must never be reached).
func TestCreateInstance_SocketPathTooLong(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	opts := testControllerOptions()
	opts.Path = "/nonexistent-binary-tf-lima-test"
	opts.Home = strings.Repeat("/segment", 20)

	controller := lima.NewController(opts)

	err := controller.CreateInstance(t.Context(),
		"this-is-a-very-long-instance-name-that-exceeds-reasonable-limits", nil)
	if !errors.Is(err, lima.ErrSocketPathTooLong) {
		t.Fatalf("CreateInstance() error = %v, want ErrSocketPathTooLong", err)
	}

	if !strings.Contains(err.Error(), "limit") {
		t.Errorf("CreateInstance() error = %v, want an actionable message naming the limit", err)
	}
}

// TestCloneInstance_SocketPathTooLong verifies CloneInstance applies the same
// socket-path guard to the clone target name before running any command.
func TestCloneInstance_SocketPathTooLong(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	opts := testControllerOptions()
	opts.Path = "/nonexistent-binary-tf-lima-test"
	opts.Home = strings.Repeat("/segment", 20)

	controller := lima.NewController(opts)

	err := controller.CloneInstance(t.Context(), "source-instance",
		"this-is-a-very-long-instance-name-that-exceeds-reasonable-limits", nil)
	if !errors.Is(err, lima.ErrSocketPathTooLong) {
		t.Fatalf("CloneInstance() error = %v, want ErrSocketPathTooLong", err)
	}
}

// ── ValidateInstance ───────────────────────────────────────────────────────────

// testValidateScript backs the ValidateInstance tests: `limactl validate`
// receives the temp config path as $3 (after the --tty=false flag) and fails
// when the config carries an unsupported vmType, mirroring Lima's authoritative
// validator rejecting a bad vm_type.
const testValidateScript = `
if [ "$1" = "validate" ]; then
	if grep -q "badvmtype" "$3"; then
		echo "validation failed: unsupported vmType badvmtype" >&2
		exit 1
	fi
	echo "config valid"
	exit 0
fi
exit 0
`

// TestValidateInstance verifies ValidateInstance writes the resolved YAML to a
// private temp file and runs `limactl validate` on it; a valid config exits 0.
func TestValidateInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl", testValidateScript)

	client := newTestController(t, fakeLimactl)

	resolved := &lima.ResolvedConfig{
		ConfigHash:     "",
		YAML:           []byte("cpus: 2\nmemory: 4GiB\n"),
		OverrideFlags:  nil,
		SetExpressions: nil,
	}

	err := client.ValidateInstance(t.Context(), testVMName, resolved)
	if err != nil {
		t.Fatalf("ValidateInstance() error = %v", err)
	}
}

// TestValidateInstance_Invalid verifies a config Lima rejects surfaces as a
// wrapped error naming the validate operation.
func TestValidateInstance_Invalid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl", testValidateScript)

	client := newTestController(t, fakeLimactl)

	resolved := &lima.ResolvedConfig{
		ConfigHash:     "",
		YAML:           []byte("vmType: badvmtype\n"),
		OverrideFlags:  nil,
		SetExpressions: nil,
	}

	err := client.ValidateInstance(t.Context(), testVMName, resolved)
	if err == nil {
		t.Fatal("ValidateInstance() expected error for invalid config, got nil")
	}

	if !strings.Contains(err.Error(), "validate instance") {
		t.Errorf("ValidateInstance() error = %v, want it to name the validate operation", err)
	}
}

// TestValidateInstance_NoConfig verifies a nil resolved config is a no-op:
// there is nothing to validate.
func TestValidateInstance_NoConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{})

	client := newTestController(t, fakeLimactl)

	err := client.ValidateInstance(t.Context(), testVMName, nil)
	if err != nil {
		t.Fatalf("ValidateInstance() with nil config error = %v", err)
	}
}

// TestValidateInstance_EmptyYAML verifies a non-nil resolved config with empty
// YAML is a no-op.
func TestValidateInstance_EmptyYAML(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{})

	client := newTestController(t, fakeLimactl)

	resolved := &lima.ResolvedConfig{
		ConfigHash:     "",
		YAML:           []byte(""),
		OverrideFlags:  nil,
		SetExpressions: nil,
	}

	err := client.ValidateInstance(t.Context(), testVMName, resolved)
	if err != nil {
		t.Fatalf("ValidateInstance() with empty YAML error = %v", err)
	}
}

// ── IsInstanceProtected ─────────────────────────────────────────────────────

func TestIsInstanceProtected(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "ErrInstanceProtected sentinel",
			err:  lima.ErrInstanceProtected,
			want: true,
		},
		{
			name: "CommandError with protected",
			err: &lima.CommandError{
				Binary:   testLimactlBinary,
				Stdout:   "",
				Args:     []string{testDeleteSubcommand, "vm"},
				ExitCode: 1,
				Stderr:   `time="2026-07-27T07:54:14+02:00" level=fatal msg="instance is protected"`,
				Cause:    errTestExit,
			},
			want: true,
		},
		{
			name: testErrUnrelated,
			err:  errTestSomething,
			want: false,
		},
		{
			name: testErrNil,
			err:  nil,
			want: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := lima.IsInstanceProtectedFunc(testCase.err)
			if got != testCase.want {
				t.Errorf("IsInstanceProtected() = %v, want %v", got, testCase.want)
			}
		})
	}
}

// ── IsInstanceExists ─────────────────────────────────────────────────────────

// TestIsInstanceExists verifies the matcher covers both limactl collision
// reasons — the plain refusal (cmd/limactl/start.go: instance `x` already
// exists) and the create-path variant naming the instance dir (pkg/instance/
// create.go: instance `x` already exists (`y`)) — and rejects unrelated
// errors.
func TestIsInstanceExists(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "ErrInstanceExists sentinel",
			err:  lima.ErrInstanceExists,
			want: true,
		},
		{
			name: "CommandError with collision",
			err: newCommandErrorWithReason([]string{testSubCommandCreate, "--name=x"},
				"instance `x` already exists"),
			want: true,
		},
		{
			name: "CommandError with collision variant",
			err: newCommandErrorWithReason([]string{testSubCommandCreate, "--name=x"},
				"instance `x` already exists (`y`)"),
			want: true,
		},
		{
			name: "CommandError with unrelated instance reason",
			err: newCommandErrorWithReason([]string{testSubCommandCreate, "--name=y"},
				"instance not found"),
			want: false,
		},
		{
			name: testErrNil,
			err:  nil,
			want: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := lima.IsInstanceExistsFunc(testCase.err)
			if got != testCase.want {
				t.Errorf("IsInstanceExists() = %v, want %v", got, testCase.want)
			}
		})
	}
}

// ── StartInstance ────────────────────────────────────────────────────────────

// TestStartInstance verifies StartInstance passes the start timeout to
// limactl via --timeout; a non-positive timeout omits the flag and keeps
// Lima's own default.
func TestStartInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name     string
		timeout  time.Duration
		wantFlag string
	}{
		{name: "with timeout", timeout: 10 * time.Minute, wantFlag: "--timeout=10m0s"},
		{name: "zero timeout keeps Lima default", timeout: 0, wantFlag: ""},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			argsFile := filepath.Join(tmpDir, "argv.log")
			fakeLimactl := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
				"printf '%s\\n' \"$*\" >> "+argsFile+"\necho instance started\n")

			client := newTestController(t, fakeLimactl)

			err := client.StartInstance(t.Context(), "test-instance", testCase.timeout)
			if err != nil {
				t.Fatalf("StartInstance() error = %v", err)
			}

			got, readErr := os.ReadFile(filepath.Clean(argsFile))
			if readErr != nil {
				t.Fatalf("read argv file: %v", readErr)
			}

			if testCase.wantFlag == "" {
				if strings.Contains(string(got), "--timeout") {
					t.Errorf("recorded argv = %q, want no --timeout flag", string(got))
				}

				return
			}

			if !strings.Contains(string(got), testCase.wantFlag) {
				t.Errorf("recorded argv = %q, want containing %q", string(got), testCase.wantFlag)
			}
		})
	}
}

// TestStartInstance_InUseSentinel verifies StartInstance wraps the driver's
// disk-in-use refusal — an additional disk locked by another instance — with
// ErrDiskInUse so consumers match it via errors.Is, and keeps the underlying
// CommandError matchable through the dual-%w wrap.
func TestStartInstance_InUseSentinel(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
		"echo 'time=\"2026-12-09T10:00:00Z\" level=fatal msg=\"in use by instance `other`\"' >&2\nexit 1\n")

	client := newTestController(t, fake)

	err := client.StartInstance(t.Context(), "test-instance", 0)
	if err == nil {
		t.Fatal("StartInstance() expected error, got nil")
	}

	if !errors.Is(err, lima.ErrDiskInUse) {
		t.Errorf("StartInstance() error = %v, want ErrDiskInUse", err)
	}

	if _, ok := errors.AsType[*lima.CommandError](err); !ok {
		t.Errorf("StartInstance() error = %v, want the underlying CommandError still matchable", err)
	}
}

// TestStartInstance_CollisionSentinel verifies StartInstance wraps the
// limactl name collision — `limactl start` refuses when the instance already
// exists (cmd/limactl/start.go) — with ErrInstanceExists so consumers match
// it via errors.Is, keeps the underlying CommandError matchable through the
// dual-%w wrap, and leaves unrelated failures unwrapped.
func TestStartInstance_CollisionSentinel(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("collision wraps ErrInstanceExists", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
			"echo 'time=\"2026-12-09T10:00:00Z\" level=fatal msg=\"instance `x` already exists\"' >&2\nexit 1\n")

		client := newTestController(t, fake)

		err := client.StartInstance(t.Context(), "test-instance", 0)
		if err == nil {
			t.Fatal("StartInstance() expected error, got nil")
		}

		if !errors.Is(err, lima.ErrInstanceExists) {
			t.Errorf("StartInstance() error = %v, want ErrInstanceExists", err)
		}

		if _, ok := errors.AsType[*lima.CommandError](err); !ok {
			t.Errorf("StartInstance() error = %v, want the underlying CommandError still matchable", err)
		}
	})

	t.Run("unrelated failure stays unwrapped", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFailingCommand(t, tmpDir, "limactl")

		client := newTestController(t, fake)

		err := client.StartInstance(t.Context(), "test-instance", 0)
		if err == nil {
			t.Fatal("StartInstance() expected error, got nil")
		}

		if errors.Is(err, lima.ErrInstanceExists) {
			t.Errorf("StartInstance() error = %v, want no ErrInstanceExists", err)
		}
	})
}

// ── StopInstance ─────────────────────────────────────────────────────────────

func TestStopInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"stop": "instance stopped",
	})

	client := newTestController(t, fakeLimactl)

	err := client.StopInstance(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("StopInstance() error = %v", err)
	}
}

// ── EditInstance ─────────────────────────────────────────────────────────────

func TestEditInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"edit": "instance edited",
	})

	client := newTestController(t, fakeLimactl)

	resolved := &lima.ResolvedConfig{
		ConfigHash:     "",
		YAML:           []byte("edited config"),
		OverrideFlags:  nil,
		SetExpressions: nil,
	}

	err := client.EditInstance(t.Context(), "test-instance", resolved)
	if err != nil {
		t.Fatalf("EditInstance() error = %v", err)
	}
}

func TestEditInstance_NoConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"edit": "instance edited",
	})

	client := newTestController(t, fakeLimactl)

	err := client.EditInstance(t.Context(), "test-instance", nil)
	if err != nil {
		t.Fatalf("EditInstance() error = %v", err)
	}
}

// ── DeleteInstance ───────────────────────────────────────────────────────────

func TestDeleteInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDeleteSubcommand: "instance deleted",
	})

	client := newTestController(t, fakeLimactl)

	err := client.DeleteInstance(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("DeleteInstance() error = %v", err)
	}
}

// TestDeleteInstance_ProtectedSentinel verifies DeleteInstance wraps Lima's
// protected-instance refusal — `limactl delete` refuses to delete a protected
// instance (pkg/instance/delete.go) — with ErrInstanceProtected so consumers
// match it via errors.Is, keeps the underlying CommandError matchable through
// the dual-%w wrap, and leaves unrelated failures unwrapped.
func TestDeleteInstance_ProtectedSentinel(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("protected refusal wraps ErrInstanceProtected", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
			"echo 'time=\"2026-12-09T10:00:00Z\" level=fatal msg=\"instance is protected "+
				"to prohibit accidental removal (Hint: use `limactl unprotect`)\"' >&2\nexit 1\n")

		client := newTestController(t, fake)

		err := client.DeleteInstance(t.Context(), "test-instance")
		if err == nil {
			t.Fatal("DeleteInstance() expected error, got nil")
		}

		if !errors.Is(err, lima.ErrInstanceProtected) {
			t.Errorf("DeleteInstance() error = %v, want ErrInstanceProtected", err)
		}

		if _, ok := errors.AsType[*lima.CommandError](err); !ok {
			t.Errorf("DeleteInstance() error = %v, want the underlying CommandError still matchable", err)
		}
	})

	t.Run("unrelated failure stays unwrapped", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
			"echo 'time=\"2026-12-09T10:00:00Z\" level=fatal msg=\"instance not found\"' >&2\nexit 1\n")

		client := newTestController(t, fake)

		err := client.DeleteInstance(t.Context(), "test-instance")
		if err == nil {
			t.Fatal("DeleteInstance() expected error, got nil")
		}

		if errors.Is(err, lima.ErrInstanceProtected) {
			t.Errorf("DeleteInstance() error = %v, want no ErrInstanceProtected", err)
		}

		if _, ok := errors.AsType[*lima.CommandError](err); !ok {
			t.Errorf("DeleteInstance() error = %v, want the underlying CommandError still matchable", err)
		}
	})
}

// ── EnableAutostart ──────────────────────────────────────────────────────────

func TestEnableAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testAutostartSubcommand: "autostart enabled",
	})

	client := newTestController(t, fakeLimactl)

	err := client.EnableAutostart(t.Context(), "test-instance", "login", true, "")
	if err != nil {
		t.Fatalf("EnableAutostart() error = %v", err)
	}
}

// TestEnableAutostartFlags pins the M7 declarative flags: condition and
// keep-alive ride along as `--condition=<c> --keep-alive=<b>` before the
// instance name (limactl autostart enable flags: --condition, --user,
// --keep-alive; cmd/limactl/autostart.go).
func TestEnableAutostartFlags(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl, argsFile := captureEditArgs(t, tmpDir)

	client := newTestController(t, fakeLimactl)

	err := client.EnableAutostart(t.Context(), "test-instance", "boot", false, "")
	if err != nil {
		t.Fatalf("EnableAutostart() error = %v", err)
	}

	want := []string{
		testAutostartSubcommand, testAutostartEnableAction, testAutostartBootFlag,
		"--keep-alive=false", testEditTargetName,
	}

	got := readEditArgs(t, argsFile)
	if !slices.Equal(got, want) {
		t.Errorf("EnableAutostart() args = %#v, want %#v", got, want)
	}
}

// TestEnableAutostartEmptyConditionDefaults pins the CLI-boundary fallback:
// an empty condition (programmatic callers that declared none) becomes Lima's
// default "login" instead of an invalid empty flag value.
func TestEnableAutostartEmptyConditionDefaults(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl, argsFile := captureEditArgs(t, tmpDir)

	client := newTestController(t, fakeLimactl)

	err := client.EnableAutostart(t.Context(), "test-instance", "", true, "")
	if err != nil {
		t.Fatalf("EnableAutostart() error = %v", err)
	}

	want := []string{
		testAutostartSubcommand, testAutostartEnableAction, "--condition=login",
		testAutostartKeepAliveFlag, testEditTargetName,
	}

	got := readEditArgs(t, argsFile)
	if !slices.Equal(got, want) {
		t.Errorf("EnableAutostart() args = %#v, want %#v", got, want)
	}
}

// TestEnableAutostartUser pins the F28 --user flag: `limactl autostart enable
// --user=<u>` carries the macOS username when set and omits the flag when
// empty (cmd/limactl/autostart.go: --user defaults to $USER, used only with
// --condition=boot).
func TestEnableAutostartUser(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name string
		user string
		want []string
	}{
		{
			name: "user flag passed when set",
			user: "bob",
			want: []string{
				testAutostartSubcommand, testAutostartEnableAction, testAutostartBootFlag,
				testAutostartKeepAliveFlag, "--user=bob", testEditTargetName,
			},
		},
		{
			name: "user flag omitted when empty",
			user: "",
			want: []string{
				testAutostartSubcommand, testAutostartEnableAction, testAutostartBootFlag,
				testAutostartKeepAliveFlag, testEditTargetName,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			fakeLimactl, argsFile := captureEditArgs(t, tmpDir)

			client := newTestController(t, fakeLimactl)

			err := client.EnableAutostart(t.Context(), "test-instance", "boot", true, test.user)
			if err != nil {
				t.Fatalf("EnableAutostart() error = %v", err)
			}

			got := readEditArgs(t, argsFile)
			if !slices.Equal(got, test.want) {
				t.Errorf("EnableAutostart() args = %#v, want %#v", got, test.want)
			}
		})
	}
}

// ── ForceStopInstance ────────────────────────────────────────────────────────

// TestForceStopInstance pins the B13 forced stop: `limactl stop --force
// <name>` (stop.go: --force, "Force stop the instance").
func TestForceStopInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl, argsFile := captureEditArgs(t, tmpDir)

	client := newTestController(t, fakeLimactl)

	err := client.ForceStopInstance(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("ForceStopInstance() error = %v", err)
	}

	want := []string{"stop", "--force", testEditTargetName}

	got := readEditArgs(t, argsFile)
	if !slices.Equal(got, want) {
		t.Errorf("ForceStopInstance() args = %#v, want %#v", got, want)
	}
}

// ── DisableAutostart ─────────────────────────────────────────────────────────

func TestDisableAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testAutostartSubcommand: "autostart disabled",
	})

	client := newTestController(t, fakeLimactl)

	err := client.DisableAutostart(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("DisableAutostart() error = %v", err)
	}
}

// ── RenameInstance ───────────────────────────────────────────────────────────

func TestRenameInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"rename": "instance renamed",
	})

	client := newTestController(t, fakeLimactl)

	err := client.RenameInstance(t.Context(), "old-name", "new-name")
	if err != nil {
		t.Fatalf("RenameInstance() error = %v", err)
	}
}

// ── CloneInstance ────────────────────────────────────────────────────────────

func TestCloneInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testSubCommandCreate: "instance cloned",
	})

	client := newTestController(t, fakeLimactl)

	err := client.CloneInstance(t.Context(), "source-instance", "clone-name", nil)
	if err != nil {
		t.Fatalf("CloneInstance() error = %v", err)
	}
}

func TestCloneInstance_WithConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testSubCommandCreate: "instance cloned",
	})

	client := newTestController(t, fakeLimactl)

	resolved := &lima.ResolvedConfig{
		ConfigHash:     "",
		YAML:           []byte("cloned config"),
		OverrideFlags:  nil,
		SetExpressions: nil,
	}

	err := client.CloneInstance(t.Context(), "source-instance", "clone-name", resolved)
	if err != nil {
		t.Fatalf("CloneInstance() error = %v", err)
	}
}

// ── ExecInInstance ───────────────────────────────────────────────────────────

func TestExecInInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"shell --tty=false my-instance -- sh -c echo": "output",
	})

	client := newTestController(t, fakeLimactl)

	err := client.ExecInInstance(t.Context(), "my-instance", "echo")
	if err != nil {
		t.Fatalf("ExecInInstance() error = %v", err)
	}
}

func TestExecInInstance_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := newTestController(t, fakeLimactl)

	err := client.ExecInInstance(t.Context(), "my-instance", "false")
	if err == nil {
		t.Fatal("ExecInInstance() expected error, got nil")
	}
}

// ── ProtectInstance ──────────────────────────────────────────────────────────

func TestProtectInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"protect": "instance protected",
	})

	client := newTestController(t, fakeLimactl)

	err := client.ProtectInstance(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("ProtectInstance() error = %v", err)
	}
}

// ── UnprotectInstance ────────────────────────────────────────────────────────

func TestUnprotectInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"unprotect": "instance unprotected",
	})

	client := newTestController(t, fakeLimactl)

	err := client.UnprotectInstance(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("UnprotectInstance() error = %v", err)
	}
}

// ── ListInstance ─────────────────────────────────────────────────────────────

func TestListInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	instanceJSON := `{` +
		`"name":"test-instance","status":"running","dir":"/Users/test/.lima/test-instance",` +
		`"vmType":"qemu","arch":"aarch64","cpus":4,"memory":8589934592,` +
		`"disk":107374182400,"sshAddress":"192.168.56.1","sshConfigFile":"",` +
		`"sshLocalPort":5522,"protected":false,"limaVersion":"2.2.1"}`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: instanceJSON,
	})

	client := newTestController(t, fakeLimactl)

	inst, err := client.ListInstance(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("ListInstance() error = %v", err)
	}

	if inst.Name != "test-instance" {
		t.Errorf("ListInstance() name = %q, want %q", inst.Name, "test-instance")
	}

	if inst.Status != "running" {
		t.Errorf("ListInstance() status = %q, want %q", inst.Status, "running")
	}
}

func TestListInstance_NotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: "",
	})

	client := newTestController(t, fakeLimactl)

	_, err := client.ListInstance(t.Context(), "nonexistent")
	if err == nil {
		t.Fatal("ListInstance() expected error for nonexistent instance, got nil")
	}

	if !errors.Is(err, lima.ErrInstanceNotFound) {
		t.Errorf("ListInstance() error = %v, want ErrInstanceNotFound", err)
	}
}

func TestListInstance_InvalidJSON(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: `not valid json {`,
	})

	client := newTestController(t, fakeLimactl)

	_, err := client.ListInstance(t.Context(), "test-instance")
	if err == nil {
		t.Fatal("ListInstance() expected error for invalid JSON, got nil")
	}

	if !strings.Contains(err.Error(), "parse Limactl list output") {
		t.Errorf("ListInstance() error = %v, want error containing 'parse Limactl list output'", err)
	}
}

func TestListInstance_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := newTestController(t, fakeLimactl)

	_, err := client.ListInstance(t.Context(), "test-instance")
	if err == nil {
		t.Fatal("ListInstance() expected error for failing limactl, got nil")
	}
}

// ── ListAllInstances ─────────────────────────────────────────────────────────

func TestListAllInstances(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	instancesJSON := `{"name":"vm1","status":"running","dir":"/Users/test/.lima/vm1",` +
		`"vmType":"qemu","arch":"aarch64","cpus":2,"memory":4294967296,` +
		`"disk":53687091200,"sshAddress":"192.168.56.2","sshConfigFile":"",` +
		`"protected":false,"limaVersion":"2.2.1"}` + "\n" +
		`{"name":"vm2","status":"stopped","dir":"/Users/test/.lima/vm2",` +
		`"vmType":"vz","arch":"aarch64","cpus":4,"memory":8589934592,` +
		`"disk":107374182400,"sshAddress":"192.168.56.3","sshConfigFile":"",` +
		`"protected":true,"limaVersion":"2.2.1"}`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: instancesJSON,
	})

	client := newTestController(t, fakeLimactl)

	instances, err := client.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(instances) != 2 {
		t.Fatalf("ListAllInstances() returned %d instances, want 2", len(instances))
	}

	if instances[0].Name != "vm1" {
		t.Errorf("instances[0].Name = %q, want %q", instances[0].Name, "vm1")
	}

	if instances[1].Name != "vm2" {
		t.Errorf("instances[1].Name = %q, want %q", instances[1].Name, "vm2")
	}

	if instances[1].Protected != true {
		t.Errorf("instances[1].Protected = %v, want true", instances[1].Protected)
	}
}

func TestListAllInstances_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: "",
	})

	client := newTestController(t, fakeLimactl)

	instances, err := client.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(instances) != 0 {
		t.Errorf("ListAllInstances() returned %d instances, want 0", len(instances))
	}
}

func TestListAllInstances_InvalidJSON(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: `not valid json {`,
	})

	client := newTestController(t, fakeLimactl)

	_, err := client.ListAllInstances(t.Context())
	if err == nil {
		t.Fatal("ListAllInstances() expected error for invalid JSON, got nil")
	}

	if !strings.Contains(err.Error(), "parse Limactl list output") {
		t.Errorf("ListAllInstances() error = %v, want error containing 'parse Limactl list output'", err)
	}
}

func TestListAllInstances_EmptyLines(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: `{"name":"a","status":"running"}

{"name":"b","status":"stopped"}` + "\n",
	})

	client := newTestController(t, fakeLimactl)

	instances, err := client.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(instances) != 2 {
		t.Errorf("ListAllInstances() returned %d instances, want 2", len(instances))
	}

	if instances[0].Name != "a" || instances[1].Name != "b" {
		t.Errorf("ListAllInstances() names = %v, want [a b]", []string{instances[0].Name, instances[1].Name})
	}
}

// ── ListAllInstances Error ───────────────────────────────────────────────────

func TestListAllInstances_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := newTestController(t, fakeLimactl)

	_, err := client.ListAllInstances(t.Context())
	if err == nil {
		t.Fatal("ListAllInstances() expected error for failing limactl, got nil")
	}
}

// newTestInstance returns a fully-specified lima.Instance for test use.
func newTestInstance(config json.RawMessage) lima.Instance {
	return lima.Instance{
		Name:                  "test-instance",
		Hostname:              "",
		Status:                "",
		Dir:                   "",
		Type:                  lima.InstanceTypeQEMU,
		Arch:                  lima.ArchAARCH64,
		CPUs:                  0,
		Memory:                0,
		Disk:                  0,
		SSHAddress:            "",
		SSHConfigFile:         "",
		SSHLocalPort:          nil,
		AutoStartedIdentifier: nil,
		AdditionalDisks:       nil,
		Protected:             false,
		LimaVersion:           "",
		Param:                 nil,
		DriverPID:             nil,
		HostAgentPID:          nil,
		Errors:                nil,
		Message:               "",
		Networks:              nil,
		Config:                config,
	}
}

// runImageLocationsTest executes the shared ImageLocations test logic.
func runImageLocationsTest(t *testing.T, got []string, want []string) {
	t.Helper()

	if len(got) != len(want) {
		t.Errorf("ImageLocations() returned %d locations, want %d", len(got), len(want))

		return
	}

	for i := 0; i < len(got) && i < len(want); i++ {
		if got[i] != want[i] {
			t.Errorf("ImageLocations()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// ── Template.ImageLocations ─────────────────────────────────────────────────

func TestTemplateImageLocations(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("multiple images", testTemplateImageLocationsMultiple)
	t.Run("empty images", testTemplateImageLocationsEmpty)
	t.Run("nil images", testTemplateImageLocationsNil)
}

func testTemplateImageLocationsMultiple(t *testing.T) {
	t.Helper()
	t.Parallel()

	got := (lima.Template{
		Images: []lima.TemplateImage{
			{Location: "https://example.com/disk.qcow2", Arch: testHostArch, Digest: "", Variant: "", ArchVariant: ""},
			{Location: "https://example.com/rootfs.ext4", Arch: testHostArch, Digest: "", Variant: "", ArchVariant: ""},
			{Location: "", Arch: lima.TestArchX86_64, Digest: "", Variant: "", ArchVariant: ""},
		},
	}).ImageLocations()

	want := []string{"https://example.com/disk.qcow2", "https://example.com/rootfs.ext4"}
	runImageLocationsTest(t, got, want)
}

func testTemplateImageLocationsEmpty(t *testing.T) {
	t.Helper()
	t.Parallel()

	got := (lima.Template{Images: []lima.TemplateImage{}}).ImageLocations()
	runImageLocationsTest(t, got, []string{})
}

func testTemplateImageLocationsNil(t *testing.T) {
	t.Helper()
	t.Parallel()

	got := (lima.Template{Images: nil}).ImageLocations()
	runImageLocationsTest(t, got, nil)
}

// ── InstanceConfigView.ImageLocations ────────────────────────────────────────

func TestInstanceConfigViewImageLocations(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("multiple images", testInstanceConfigViewImageLocationsMultiple)
	t.Run("empty images", testInstanceConfigViewImageLocationsEmpty)
	t.Run("nil images", testInstanceConfigViewImageLocationsNil)
}

// newConfigView builds an InstanceConfigView carrying only image locations;
// exhaustruct requires every field to be listed, and these tests only care
// about images.
func newConfigView(images []lima.Image) lima.InstanceConfigView {
	return lima.InstanceConfigView{
		Images:          images,
		User:            nil,
		Plain:           nil,
		Mounts:          nil,
		PortForwards:    nil,
		AdditionalDisks: nil,
	}
}

func testInstanceConfigViewImageLocationsMultiple(t *testing.T) {
	t.Helper()
	t.Parallel()

	got := newConfigView([]lima.Image{
		{Location: "https://example.com/disk1.qcow2", Arch: testHostArch},
		{Location: "https://example.com/disk2.qcow2", Arch: testHostArch},
		{Location: "", Arch: lima.TestArchX86_64},
	}).ImageLocations()

	want := []string{"https://example.com/disk1.qcow2", "https://example.com/disk2.qcow2"}
	runImageLocationsTest(t, got, want)
}

func testInstanceConfigViewImageLocationsEmpty(t *testing.T) {
	t.Helper()
	t.Parallel()

	got := newConfigView([]lima.Image{}).ImageLocations()
	runImageLocationsTest(t, got, []string{})
}

func testInstanceConfigViewImageLocationsNil(t *testing.T) {
	t.Helper()
	t.Parallel()

	got := newConfigView(nil).ImageLocations()
	runImageLocationsTest(t, got, nil)
}

// ── ResolveTemplate ─────────────────────────────────────────────────────────

func TestResolveTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	yamlOutput := `images:
- location: https://example.com/template-disk.qcow2
  arch: testHostArch
- location: https://example.com/template-rootfs.ext4
  arch: testHostArch`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"template": yamlOutput,
	})

	client := newTestController(t, fakeLimactl)

	tmpl, err := client.ResolveTemplate(t.Context(), "ubuntu")
	if err != nil {
		t.Fatalf("ResolveTemplate() error = %v", err)
	}

	if len(tmpl.Images) != 2 {
		t.Fatalf("ResolveTemplate() returned %d images, want 2", len(tmpl.Images))
	}

	if tmpl.Images[0].Location != "https://example.com/template-disk.qcow2" {
		t.Errorf(
			"ResolveTemplate() image[0].Location = %q, want %q",
			tmpl.Images[0].Location,
			"https://example.com/template-disk.qcow2",
		)
	}
}

func TestResolveTemplate_InvalidYAML(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"template": `not valid yaml: [`,
	})

	client := newTestController(t, fakeLimactl)

	_, err := client.ResolveTemplate(t.Context(), "ubuntu")
	if err == nil {
		t.Fatal("ResolveTemplate() expected error for invalid YAML, got nil")
	}

	if !strings.Contains(err.Error(), "parse resolved template") {
		t.Errorf("ResolveTemplate() error = %v, want error containing 'parse resolved template'", err)
	}
}

func TestResolveTemplate_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := newTestController(t, fakeLimactl)

	_, err := client.ResolveTemplate(t.Context(), "ubuntu")
	if err == nil {
		t.Fatal("ResolveTemplate() expected error for failing limactl, got nil")
	}

	if !strings.Contains(err.Error(), "resolve template") {
		t.Errorf("ResolveTemplate() error = %v, want error containing 'resolve template'", err)
	}
}

// ── VerifyTemplate ───────────────────────────────────────────────────────────

// mockTemplateClientWithTemplate returns a configurable template.
type mockTemplateClientWithTemplate struct {
	tmpl lima.Template
}

func (m *mockTemplateClientWithTemplate) ResolveTemplate(_ context.Context, _ string) (lima.Template, error) {
	return m.tmpl, nil
}

func TestVerifyTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("consistent match", testVerifyTemplateConsistentMatch)
	t.Run("mismatch", testVerifyTemplateMismatch)
	t.Run("unknown - no instance images", testVerifyTemplateUnknownNoInstance)
	t.Run("unknown - no template images", testVerifyTemplateUnknownNoTemplate)
}

func testVerifyTemplateConsistentMatch(t *testing.T) {
	t.Helper()
	t.Parallel()

	instConfig := newConfigView([]lima.Image{
		{Location: "https://example.com/shared-image.qcow2", Arch: testHostArch},
		{Location: "https://example.com/unique-image.qcow2", Arch: testHostArch},
	})
	tmpl := lima.Template{
		Images: []lima.TemplateImage{
			{Location: "https://example.com/shared-image.qcow2", Arch: testHostArch, Digest: "", Variant: "", ArchVariant: ""},
			{Location: "https://example.com/template-only.qcow2", Arch: testHostArch, Digest: "", Variant: "", ArchVariant: ""},
		},
	}
	runVerifyTemplateWithConfig(t, instConfig, tmpl, lima.TemplateConsistent)
}

func testVerifyTemplateMismatch(t *testing.T) {
	t.Helper()
	t.Parallel()

	instConfig := newConfigView([]lima.Image{
		{Location: "https://example.com/instance-only.qcow2", Arch: testHostArch},
	})
	tmpl := lima.Template{
		Images: []lima.TemplateImage{
			{Location: "https://example.com/template-only.qcow2", Arch: testHostArch, Digest: "", Variant: "", ArchVariant: ""},
		},
	}
	runVerifyTemplateWithConfig(t, instConfig, tmpl, lima.TemplateMismatch)
}

func testVerifyTemplateUnknownNoInstance(t *testing.T) {
	t.Helper()
	t.Parallel()

	instConfig := newConfigView([]lima.Image{})
	tmpl := lima.Template{
		Images: []lima.TemplateImage{
			{Location: "https://example.com/template.qcow2", Arch: testHostArch, Digest: "", Variant: "", ArchVariant: ""},
		},
	}
	runVerifyTemplateWithConfig(t, instConfig, tmpl, lima.TemplateUnknown)
}

func testVerifyTemplateUnknownNoTemplate(t *testing.T) {
	t.Helper()
	t.Parallel()

	instConfig := newConfigView([]lima.Image{
		{Location: "https://example.com/instance.qcow2", Arch: testHostArch},
	})
	tmpl := lima.Template{Images: []lima.TemplateImage{}}
	runVerifyTemplateWithConfig(t, instConfig, tmpl, lima.TemplateUnknown)
}

// runVerifyTemplate executes a single VerifyTemplate test case.
func runVerifyTemplate(t *testing.T, configBytes json.RawMessage, tmpl lima.Template, want lima.TemplateMatch) {
	t.Helper()

	inst := newTestInstance(configBytes)
	client := &mockTemplateClientWithTemplate{tmpl: tmpl}

	result, err := lima.VerifyTemplateFunc(t.Context(), client, "ubuntu", inst)
	if err != nil {
		t.Fatalf("VerifyTemplate() error = %v", err)
	}

	if result != want {
		t.Errorf("VerifyTemplate() = %v, want %v", result, want)
	}
}

// runVerifyTemplateWithConfig marshals instConfig and runs a VerifyTemplate test case.
func runVerifyTemplateWithConfig(
	t *testing.T,
	instConfig lima.InstanceConfigView,
	tmpl lima.Template,
	want lima.TemplateMatch,
) {
	t.Helper()

	configBytes, err := json.Marshal(instConfig)
	if err != nil {
		t.Fatalf("failed to marshal config: %v", err)
	}

	runVerifyTemplate(t, configBytes, tmpl, want)
}

func TestVerifyTemplate_InvalidConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	inst := newTestInstance([]byte(`not valid json {`))
	client := &mockTemplateClient{}

	_, err := lima.VerifyTemplateFunc(t.Context(), client, "ubuntu", inst)
	if err == nil {
		t.Fatal("VerifyTemplate() expected error for invalid config JSON, got nil")
	}

	if !strings.Contains(err.Error(), "parse instance config") {
		t.Errorf("VerifyTemplate() error = %v, want error containing 'parse instance config'", err)
	}
}

func TestVerifyTemplate_ResolveError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	inst := newTestInstance(func() json.RawMessage {
		jsonBytes, marshalErr := json.Marshal(newConfigView([]lima.Image{
			{Location: "https://example.com/img.qcow2", Arch: testHostArch},
		}))
		if marshalErr != nil {
			panic(marshalErr)
		}

		return jsonBytes
	}())

	client := &mockTemplateClientError{}

	_, err := lima.VerifyTemplateFunc(t.Context(), client, "ubuntu", inst)
	if err == nil {
		t.Fatal("VerifyTemplate() expected error for template resolve failure, got nil")
	}

	if !strings.Contains(err.Error(), "resolve template") {
		t.Errorf("VerifyTemplate() error = %v, want error containing 'resolve template'", err)
	}
}

func TestListInstance_UnmatchedInstances(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Create a custom fake that writes to stderr (not stdout).
	script := `#!/bin/sh
echo "unmatched instances" >&2
exit 1
`

	binaryPath := helpers.CreateFakeScriptCommand(t, tmpDir, lima.TestLimactlBinary, script)

	client := lima.Controller{
		Path:          binaryPath,
		Home:          "",
		Environment:   nil,
		NamePrefix:    "",
		VersionParser: testVersionFactory(),
		WaitDelay:     0,
		MinVersion:    nil,
		MaxVersion:    nil,

		Transport: nil,
	}

	_, err := client.ListInstance(context.Background(), "my-inst")
	if err == nil {
		t.Fatal("ListInstance() expected error, got nil")
	}

	if !errors.Is(err, lima.ErrInstanceNotFound) {
		t.Errorf("ListInstance() error = %v, want ErrInstanceNotFound", err)
	}
}

// TestListInstanceNotFoundStructured verifies ListInstance classifies
// ErrInstanceNotFound through the structured commandError message (the
// sanitised reason) rather than a substring of the formatted error string,
// so a reworded Lima message cannot silently break absence polling.
func TestListInstanceNotFoundStructured(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("plain stderr reason", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
			"echo \"Error: unmatched instances: foo\" >&2\nexit 1\n")

		client := newTestController(t, fake)

		_, err := client.ListInstance(t.Context(), "foo")
		if !errors.Is(err, lima.ErrInstanceNotFound) {
			t.Errorf("ListInstance() error = %v, want ErrInstanceNotFound", err)
		}
	})

	t.Run("logrus-decorated reason", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
			"echo 'time=\"2026-12-08T10:00:00Z\" level=fatal msg=\"unmatched instances: foo\"' >&2\nexit 1\n")

		client := newTestController(t, fake)

		_, err := client.ListInstance(t.Context(), "foo")
		if !errors.Is(err, lima.ErrInstanceNotFound) {
			t.Errorf("ListInstance() error = %v, want ErrInstanceNotFound", err)
		}
	})

	t.Run("reason case difference still classifies", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
			"echo \"Error: Unmatched instances: foo\" >&2\nexit 1\n")

		client := newTestController(t, fake)

		_, err := client.ListInstance(t.Context(), "foo")
		if !errors.Is(err, lima.ErrInstanceNotFound) {
			t.Errorf("ListInstance() error = %v, want ErrInstanceNotFound", err)
		}
	})
}

// ── Service CreateInstance/CloneInstance with KeyedLock=nil ────────────────

func TestCreateInstance_RunWithStdinError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := newTestController(t, fakeLimactl)

	// YAML passes validateYAMLConfig (non-empty + images) but the binary fails.
	resolved := &lima.ResolvedConfig{
		ConfigHash: "",
		YAML: []byte("cpus: 2\nimages:\n" +
			"  - location: https://example.com/image.qcow2\n" +
			"    arch: x86_64\n" +
			"    digest: sha256:abc123\n"),
		OverrideFlags:  nil,
		SetExpressions: nil,
	}

	err := client.CreateInstance(t.Context(), "test-instance", resolved)
	if err == nil {
		t.Fatal("CreateInstance() expected error for failing limactl with valid YAML, got nil")
	}

	if errors.Is(err, lima.ErrEmptyConfig) || errors.Is(err, lima.ErrInstanceRequiresImages) {
		t.Errorf("CreateInstance() error = %v, want RunWithStdin error, not config validation", err)
	}
}

// ── Test Image Selection ─────────────────────────────────────────────────────

func TestTestImageForArch(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cases := []struct {
		goarch string
		want   lima.InstanceImage
	}{
		{testGoArchAMD64, lima.InstanceImage{
			Location:    lima.TestAlpineImageURLX8664,
			Arch:        lima.ArchX86_64,
			Digest:      lima.TestAlpineImageDigestX8664,
			Variant:     "",
			ArchVariant: "",
			Kernel:      nil,
			Initrd:      nil,
		}},
		{testGoArchARM64, lima.InstanceImage{
			Location:    lima.TestAlpineImageURL,
			Arch:        lima.ArchAARCH64,
			Digest:      lima.TestAlpineImageDigest,
			Variant:     "",
			ArchVariant: "",
			Kernel:      nil,
			Initrd:      nil,
		}},
		{"ppc64le", lima.InstanceImage{ // unknown arch: aarch64 fallback
			Location:    lima.TestAlpineImageURL,
			Arch:        lima.ArchAARCH64,
			Digest:      lima.TestAlpineImageDigest,
			Variant:     "",
			ArchVariant: "",
			Kernel:      nil,
			Initrd:      nil,
		}},
	}

	for _, tc := range cases {
		if got := testImageForArch(tc.goarch); got != tc.want {
			t.Errorf("testImageForArch(%q) = %+v, want %+v", tc.goarch, got, tc.want)
		}
	}
}

// ── Host Edit Helpers ────────────────────────────────────────────────────────

func TestHostEditVMType(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if got := hostEditVMType("darwin"); got != lima.InstanceTypeVZ {
		t.Errorf("hostEditVMType(darwin) = %q, want %q", got, lima.InstanceTypeVZ)
	}

	if got := hostEditVMType("linux"); got != "" {
		t.Errorf("hostEditVMType(linux) = %q, want empty (host-native)", got)
	}
}

func TestHostEditMountType(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if got := hostEditMountType("darwin"); got != lima.MountTypeReverseSSHFS {
		t.Errorf("hostEditMountType(darwin) = %q, want %q", got, lima.MountTypeReverseSSHFS)
	}

	if got := hostEditMountType("linux"); got != "" {
		t.Errorf("hostEditMountType(linux) = %q, want empty (host-native)", got)
	}
}
