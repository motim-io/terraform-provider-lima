package helpers_test

import (
	"os"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

const (
	beforeOutput = "before"
	afterOutput  = "after"
	diskListJSON = "disk list --json"
)

func TestTestTarget(t *testing.T) {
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
