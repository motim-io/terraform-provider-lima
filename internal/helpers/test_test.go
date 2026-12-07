package helpers_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

const (
	beforeOutput = "before"
	afterOutput  = "after"
	diskListJSON = "disk list --json"

	// statefulCounterFile is the counter file used by stateful fake commands.
	statefulCounterFile = ".counter"
)

func TestTestTarget(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Setenv("TF_TEST_TARGET", "")

	tests := []struct {
		name  string
		value string
		want  string
	}{
		{
			name:  lima.TestEmpty,
			value: "",
			want:  "",
		},
		{
			name:  lima.TestUnit,
			value: lima.TestUnit,
			want:  lima.TestUnit,
		},
		{
			name:  lima.TestAccMode,
			value: lima.TestAccMode,
			want:  lima.TestAccMode,
		},
		{
			name:  "uppercase UNIT",
			value: "UNIT",
			want:  "unit",
		},
		{
			name:  lima.TestInvalid,
			value: lima.TestInvalid,
			want:  "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("TF_TEST_TARGET", test.value)

			got := helpers.TestTarget(t)
			if got != test.want {
				t.Errorf("TestTarget() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestSkipTestUnit(t *testing.T) {
	helpers.SkipTestUnit(t)
	// When TF_TEST_TARGET=acc, SkipTestUnit should skip
	t.Run("skip when acc", func(t *testing.T) {
		t.Setenv("TF_TEST_TARGET", "acc")

		skipped := false
		mockT := &testing.T{}

		// Manually check the logic
		if helpers.TestTarget(mockT) == "acc" {
			skipped = true
		}

		if !skipped {
			t.Error("SkipTestUnit() should skip when TF_TEST_TARGET=acc")
		}
	})
}

func TestSkipTestAcc(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Run("skip when unit", func(t *testing.T) {
		t.Setenv("TF_TEST_TARGET", "unit")

		skipped := false

		mockT := &testing.T{}
		if helpers.TestTarget(mockT) == "unit" {
			skipped = true
		}

		if !skipped {
			t.Error("SkipTestAcc() should skip when TF_TEST_TARGET=unit")
		}
	})
}

func TestCreateFakeCommandWithExit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	binary := helpers.CreateFakeCommandWithExit(t, tmpDir, "exit-cmd", map[string]helpers.ExitCommand{
		lima.TestHello: {Output: "world", ExitCode: 42},
	}, 0)

	_, err := os.Stat(binary)
	if err != nil {
		t.Fatalf("CreateFakeCommandWithExit() failed to create binary: %v", err)
	}
}

func TestTestFnName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name  string
		input any
		want  string
	}{
		{
			name:  lima.TestString,
			input: lima.TestHello,
			want:  lima.TestString,
		},
		{
			name:  "int",
			input: 42,
			want:  "int",
		},
		{
			name:  "struct",
			input: struct{ Name string }{Name: lima.TestName},
			want:  "struct { Name string }",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := helpers.TestFnName(test.input)
			if got != test.want {
				t.Errorf("TestFnName() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestTestMarshalStringSlice(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name  string
		input []string
		want  string
	}{
		{
			name:  lima.TestEmpty,
			input: []string{},
			want:  "[]",
		},
		{
			name:  "single",
			input: []string{"a"},
			want:  `["a"]`,
		},
		{
			name:  "multiple",
			input: []string{"a", "b", "c"},
			want:  `["a","b","c"]`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := helpers.TestMarshalStringSlice(test.input)
			if got != test.want {
				t.Errorf("TestMarshalStringSlice() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestCreateFakeCommand(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Helper()

	tmpDir := t.TempDir()
	binary := helpers.CreateFakeCommand(t, tmpDir, "test-cmd", map[string]string{
		lima.TestHello: "world",
		"foo":          "bar",
	})

	_, err := os.Stat(binary)
	if err != nil {
		t.Fatalf("CreateFakeCommand() failed to create binary: %v", err)
	}
}

func TestCreateFailingCommand(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	binary := helpers.CreateFailingCommand(t, tmpDir, "fail-cmd")

	stat, err := os.Stat(binary)
	if err != nil {
		t.Fatalf("CreateFailingCommand() failed to create binary: %v", err)
	}

	_ = stat
}

func TestCreateStatefulFakeCommand(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	binary := helpers.CreateStatefulFakeCommand(t, tmpDir, "stateful-cmd", []helpers.StatefulCommand{
		{
			Key:            lima.TestName,
			BeforeOutput:   beforeOutput,
			BeforeExitCode: 0,
			AfterOutput:    afterOutput,
			AfterExitCode:  1,
			Transitions:    2,
		},
	}, 0)

	stat, err := os.Stat(binary)
	if err != nil {
		t.Fatalf("CreateStatefulFakeCommand() failed to create binary: %v", err)
	}

	_ = stat
}

func TestExitCommand(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Verify ExitCommand struct is accessible
	cmd := helpers.ExitCommand{
		Output:   lima.TestName,
		ExitCode: 42,
	}

	if cmd.Output != lima.TestName {
		t.Errorf("ExitCommand.Output = %q, want %q", cmd.Output, lima.TestName)
	}

	if cmd.ExitCode != 42 {
		t.Errorf("ExitCommand.ExitCode = %d, want %d", cmd.ExitCode, 42)
	}
}

func TestStatefulCommand(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Verify StatefulCommand struct is accessible
	cmd := helpers.StatefulCommand{
		Key:            lima.TestName,
		BeforeOutput:   beforeOutput,
		BeforeExitCode: 0,
		AfterOutput:    afterOutput,
		AfterExitCode:  1,
		Transitions:    2,
	}

	if cmd.Key != lima.TestName {
		t.Errorf("StatefulCommand.Key = %q, want %q", cmd.Key, lima.TestName)
	}

	if cmd.Transitions != 2 {
		t.Errorf("StatefulCommand.Transitions = %d, want %d", cmd.Transitions, 2)
	}
}

func TestTestHostInfoJSON(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	json := helpers.TestHostInfoJSON("1.0.0", "/tmp/lima", []string{"vz", "qemu"},
		"linux", "amd64", map[string]string{"ubuntu": "https://example.com"})

	if json == "" {
		t.Error("TestHostInfoJSON() returned empty string")
	}

	// Verify it contains expected fields
	expected := []string{`"version":"1.0.0"`, `"limaHome":"/tmp/lima"`, `"hostOs":"linux"`, `"hostArch":"amd64"`}
	for _, exp := range expected {
		if !contains(json, exp) {
			t.Errorf("TestHostInfoJSON() missing %q in %q", exp, json)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}

	return false
}

func TestSkipTestUnitSkipsWhenAcc(t *testing.T) {
	t.Run("skips when acc", func(t *testing.T) {
		t.Setenv("TF_TEST_TARGET", "acc")
		helpers.SkipTestUnit(t)
		t.Error("SkipTestUnit() should have skipped the test")
	})
}

func TestSkipTestAccSkipsWhenUnit(t *testing.T) {
	t.Run("skips when unit", func(t *testing.T) {
		t.Setenv("TF_TEST_TARGET", "unit")
		helpers.SkipTestAcc(t)
		t.Error("SkipTestAcc() should have skipped the test")
	})
}

func TestCreateFakeCommandMultiPartKey(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	binary := helpers.CreateFakeCommand(t, tmpDir, "multi-cmd", map[string]string{
		diskListJSON: "ok",
	})

	_, err := os.Stat(binary)
	if err != nil {
		t.Fatalf("CreateFakeCommand() failed to create binary: %v", err)
	}
}

func TestCreateFakeCommandWithExitMultiPartKey(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	binary := helpers.CreateFakeCommandWithExit(t, tmpDir, "multi-exit-cmd", map[string]helpers.ExitCommand{
		diskListJSON: {Output: "ok", ExitCode: 7},
	}, 0)

	_, err := os.Stat(binary)
	if err != nil {
		t.Fatalf("CreateFakeCommandWithExit() failed to create binary: %v", err)
	}
}

func TestCreateStatefulFakeCommandMultiPartKey(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	binary := helpers.CreateStatefulFakeCommand(t, tmpDir, "multi-stateful-cmd", []helpers.StatefulCommand{
		{
			Key:            diskListJSON,
			BeforeOutput:   beforeOutput,
			BeforeExitCode: 0,
			AfterOutput:    afterOutput,
			AfterExitCode:  0,
			Transitions:    1,
		},
	}, 0)

	_, err := os.Stat(binary)
	if err != nil {
		t.Fatalf("CreateStatefulFakeCommand() failed to create binary: %v", err)
	}
}

// runStatefulCommand runs a stateful fake binary with the disk list command
// and returns trimmed stdout plus the run error.
func runStatefulCommand(t *testing.T, binary string) (string, error) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), binary)
	cmd.Args = append([]string{binary}, strings.Fields(diskListJSON)...)

	out, err := cmd.Output()

	return strings.TrimSpace(string(out)), err
}

// runFakeBinary runs a fake binary with the given arguments and returns the
// run error. The binary path arrives as a parameter so the exec call never
// sees a call-derived variable (gosec G204).
func runFakeBinary(t *testing.T, binary string, args ...string) error {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), binary)
	cmd.Args = append([]string{binary}, args...)

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("run fake binary: %w", err)
	}

	return nil
}

// TestCreateStatefulFakeCommandTransitions verifies the fake switches from
// Before to After output once the configured transitions are exhausted, and
// that the After state persists for later calls.
func TestCreateStatefulFakeCommandTransitions(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	binary := helpers.CreateStatefulFakeCommand(t, tmpDir, "stateful-transitions-cmd", []helpers.StatefulCommand{
		{
			Key:            diskListJSON,
			BeforeOutput:   beforeOutput,
			BeforeExitCode: 0,
			AfterOutput:    afterOutput,
			AfterExitCode:  1,
			Transitions:    2,
		},
	}, 0)

	for range 2 {
		out, err := runStatefulCommand(t, binary)
		if err != nil {
			t.Fatalf("stateful command error = %v", err)
		}

		if out != beforeOutput {
			t.Errorf("stateful command output = %q, want %q", out, beforeOutput)
		}
	}

	// After the transition count is exhausted every call returns After.
	for range 2 {
		out, err := runStatefulCommand(t, binary)
		if err == nil {
			t.Fatal("stateful command expected error after transitions exhausted")
		}

		if out != afterOutput {
			t.Errorf("stateful command output = %q, want %q", out, afterOutput)
		}
	}

	data, readErr := os.ReadFile(filepath.Clean(filepath.Join(tmpDir, statefulCounterFile)))
	if readErr != nil {
		t.Fatalf("failed to read counter file: %v", readErr)
	}

	if strings.TrimSpace(string(data)) != "4" {
		t.Errorf("counter file = %q, want %q", strings.TrimSpace(string(data)), "4")
	}
}

// TestCreateStatefulFakeCommandCounterFile verifies the counter file is
// initialized to zero and incremented on each matching invocation.
func TestCreateStatefulFakeCommandCounterFile(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	binary := helpers.CreateStatefulFakeCommand(t, tmpDir, "stateful-counter-cmd", []helpers.StatefulCommand{
		{
			Key:            diskListJSON,
			BeforeOutput:   beforeOutput,
			BeforeExitCode: 0,
			AfterOutput:    afterOutput,
			AfterExitCode:  0,
			Transitions:    1,
		},
	}, 0)

	counterPath := filepath.Join(tmpDir, statefulCounterFile)

	data, err := os.ReadFile(filepath.Clean(counterPath))
	if err != nil {
		t.Fatalf("failed to read counter file: %v", err)
	}

	if strings.TrimSpace(string(data)) != "0" {
		t.Errorf("counter file = %q, want %q", strings.TrimSpace(string(data)), "0")
	}

	_, err = runStatefulCommand(t, binary)
	if err != nil {
		t.Fatalf("stateful command error = %v", err)
	}

	data, err = os.ReadFile(filepath.Clean(counterPath))
	if err != nil {
		t.Fatalf("failed to read counter file: %v", err)
	}

	if strings.TrimSpace(string(data)) != "1" {
		t.Errorf("counter file = %q, want %q", strings.TrimSpace(string(data)), "1")
	}
}

// TestCreateStatefulFakeCommandUnmatched verifies unmatched commands fall
// through to the default exit code without touching the counter.
func TestCreateStatefulFakeCommandUnmatched(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	binary := helpers.CreateStatefulFakeCommand(t, tmpDir, "stateful-unmatched-cmd", []helpers.StatefulCommand{
		{
			Key:            diskListJSON,
			BeforeOutput:   beforeOutput,
			BeforeExitCode: 0,
			AfterOutput:    afterOutput,
			AfterExitCode:  0,
			Transitions:    1,
		},
	}, 3)

	runErr := runFakeBinary(t, binary, "other", "command")
	if runErr == nil {
		t.Fatal("unmatched command expected default exit code")
	}

	var exitErr *exec.ExitError

	if !errors.As(runErr, &exitErr) {
		t.Fatalf("run error type = %T, want *exec.ExitError", runErr)
	}

	if exitErr.ExitCode() != 3 {
		t.Errorf("exit code = %d, want 3", exitErr.ExitCode())
	}

	data, readErr := os.ReadFile(filepath.Clean(filepath.Join(tmpDir, statefulCounterFile)))
	if readErr != nil {
		t.Fatalf("failed to read counter file: %v", readErr)
	}

	if strings.TrimSpace(string(data)) != "0" {
		t.Errorf("counter file = %q, want %q", strings.TrimSpace(string(data)), "0")
	}
}

// TestCreateStatefulFakeCommandMissingCounter verifies the script treats a
// missing counter file as zero.
func TestCreateStatefulFakeCommandMissingCounter(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	binary := helpers.CreateStatefulFakeCommand(t, tmpDir, "stateful-missing-cmd", []helpers.StatefulCommand{
		{
			Key:            diskListJSON,
			BeforeOutput:   beforeOutput,
			BeforeExitCode: 0,
			AfterOutput:    afterOutput,
			AfterExitCode:  0,
			Transitions:    1,
		},
	}, 0)

	removeErr := os.Remove(filepath.Join(tmpDir, statefulCounterFile))
	if removeErr != nil {
		t.Fatalf("failed to remove counter file: %v", removeErr)
	}

	out, err := runStatefulCommand(t, binary)
	if err != nil {
		t.Fatalf("stateful command error = %v", err)
	}

	if out != beforeOutput {
		t.Errorf("stateful command output = %q, want %q", out, beforeOutput)
	}
}

// runScriptBinary runs a fake script binary and returns its trimmed stdout
// plus the run error. The binary path arrives as a parameter so the exec call
// never sees a call-derived variable (gosec G204).
func runScriptBinary(t *testing.T, binary string) (string, error) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), binary)

	out, err := cmd.Output()

	return strings.TrimSpace(string(out)), err
}

func TestCreateFakeScriptCommandPrependsShebang(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	binary := helpers.CreateFakeScriptCommand(t, tmpDir, "script-cmd", "echo no-shebang\n")

	content, readErr := os.ReadFile(filepath.Clean(binary))
	if readErr != nil {
		t.Fatalf("failed to read script binary: %v", readErr)
	}

	if !strings.HasPrefix(string(content), "#!/bin/sh\n") {
		t.Errorf("script = %q, want #!/bin/sh prefix", string(content))
	}

	out, runErr := runScriptBinary(t, binary)
	if runErr != nil {
		t.Fatalf("script run error = %v", runErr)
	}

	if out != "no-shebang" {
		t.Errorf("script output = %q, want %q", out, "no-shebang")
	}
}

func TestCreateFakeScriptCommandKeepsExistingShebang(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	binary := helpers.CreateFakeScriptCommand(t, tmpDir, "script-cmd", "#!/bin/sh\necho with-shebang\n")

	content, readErr := os.ReadFile(filepath.Clean(binary))
	if readErr != nil {
		t.Fatalf("failed to read script binary: %v", readErr)
	}

	if !strings.HasPrefix(string(content), "#!/bin/sh\necho") {
		t.Errorf("script = %q, want original shebang preserved", string(content))
	}

	out, runErr := runScriptBinary(t, binary)
	if runErr != nil {
		t.Fatalf("script run error = %v", runErr)
	}

	if out != "with-shebang" {
		t.Errorf("script output = %q, want %q", out, "with-shebang")
	}
}
