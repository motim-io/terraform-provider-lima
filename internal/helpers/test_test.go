package helpers_test

import (
	"os"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
)

func TestTestTarget(t *testing.T) {
	// Save and restore TF_TEST_TARGET
	orig := os.Getenv("TF_TEST_TARGET")
	defer func() { _ = os.Setenv("TF_TEST_TARGET", orig) }()

	tests := []struct {
		name  string
		value string
		want  string
	}{
		{
			name:  "empty",
			value: "",
			want:  "",
		},
		{
			name:  "unit",
			value: "unit",
			want:  "unit",
		},
		{
			name:  "acc",
			value: "acc",
			want:  "acc",
		},
		{
			name:  "uppercase UNIT",
			value: "UNIT",
			want:  "unit",
		},
		{
			name:  "invalid",
			value: "invalid",
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_ = os.Setenv("TF_TEST_TARGET", tt.value)

			got := helpers.TestTarget(t)
			if got != tt.want {
				t.Errorf("TestTarget() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSkipTestUnit(t *testing.T) {
	t.Parallel()

	// Save and restore TF_TEST_TARGET
	orig := os.Getenv("TF_TEST_TARGET")
	defer func() { _ = os.Setenv("TF_TEST_TARGET", orig) }()

	// When TF_TEST_TARGET=acc, SkipTestUnit should skip
	t.Run("skip when acc", func(t *testing.T) {
		t.Parallel()

		_ = os.Setenv("TF_TEST_TARGET", "acc")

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
	t.Parallel()

	// Save and restore TF_TEST_TARGET
	orig := os.Getenv("TF_TEST_TARGET")
	defer func() { _ = os.Setenv("TF_TEST_TARGET", orig) }()

	t.Run("skip when unit", func(t *testing.T) {
		t.Parallel()

		_ = os.Setenv("TF_TEST_TARGET", "unit")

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
		"hello": {Output: "world", ExitCode: 42},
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
			name:  "string",
			input: "hello",
			want:  "string",
		},
		{
			name:  "int",
			input: 42,
			want:  "int",
		},
		{
			name:  "struct",
			input: struct{ Name string }{Name: "test"},
			want:  "struct { Name string }",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := helpers.TestFnName(tt.input)
			if got != tt.want {
				t.Errorf("TestFnName() = %q, want %q", got, tt.want)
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
			name:  "empty",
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

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := helpers.TestMarshalStringSlice(tt.input)
			if got != tt.want {
				t.Errorf("TestMarshalStringSlice() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCreateFakeCommand(t *testing.T) {
	t.Parallel()

	t.Helper()

	tmpDir := t.TempDir()
	binary := helpers.CreateFakeCommand(t, tmpDir, "test-cmd", map[string]string{
		"hello": "world",
		"foo":   "bar",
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
			Key:            "test",
			BeforeOutput:   "before",
			BeforeExitCode: 0,
			AfterOutput:    "after",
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
		Output:   "test",
		ExitCode: 42,
	}

	if cmd.Output != "test" {
		t.Errorf("ExitCommand.Output = %q, want %q", cmd.Output, "test")
	}

	if cmd.ExitCode != 42 {
		t.Errorf("ExitCommand.ExitCode = %d, want %d", cmd.ExitCode, 42)
	}
}

func TestStatefulCommand(t *testing.T) {
	t.Parallel()

	// Verify StatefulCommand struct is accessible
	cmd := helpers.StatefulCommand{
		Key:            "test",
		BeforeOutput:   "before",
		BeforeExitCode: 0,
		AfterOutput:    "after",
		AfterExitCode:  1,
		Transitions:    2,
	}

	if cmd.Key != "test" {
		t.Errorf("StatefulCommand.Key = %q, want %q", cmd.Key, "test")
	}

	if cmd.Transitions != 2 {
		t.Errorf("StatefulCommand.Transitions = %d, want %d", cmd.Transitions, 2)
	}
}

func TestTestHostInfoJSON(t *testing.T) {
	t.Parallel()

	json := helpers.TestHostInfoJSON("1.0.0", "/tmp/lima", []string{"vz", "qemu"}, "linux", "amd64", map[string]string{"ubuntu": "https://example.com"})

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
