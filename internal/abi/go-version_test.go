package abi_test

import (
	"testing"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/abi/interfaces"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// mockVersion is a mock implementation of interfaces.Version for testing wrong-type cases.
type mockVersion struct{}

func (mockVersion) LessThan(_ interfaces.Version) bool    { return false }
func (mockVersion) GreaterThan(_ interfaces.Version) bool { return false }
func (mockVersion) Original() string                      { return "mock" }

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		wantErr bool
		wantVer string
	}{
		{
			name:    "valid version",
			input:   lima.TestVersionString,
			wantErr: false,
			wantVer: lima.TestVersionString,
		},
		{
			name:    "valid version with pre-release",
			input:   "2.0.0-alpha",
			wantErr: false,
			wantVer: "2.0.0-alpha",
		},
		{
			name:    "invalid version",
			input:   "not-a-version",
			wantErr: true,
			wantVer: "",
		},
		{
			name:    "empty version",
			input:   "",
			wantErr: true,
			wantVer: "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			v := abi.GoVersion{}

			result, err := v.Parse(test.input)
			if test.wantErr {
				if err == nil {
					t.Error("Parse() expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("Parse() unexpected error: %v", err)
			}

			if result.Original() != test.wantVer {
				t.Errorf("Parse() = %q, want %q", result.Original(), test.wantVer)
			}
		})
	}
}

func TestLessThan(t *testing.T) {
	t.Parallel()

	v1 := abi.GoVersion{}
	parsed1, _ := v1.Parse("1.0.0")

	v2 := abi.GoVersion{}
	parsed2, _ := v2.Parse("2.0.0")

	v3 := abi.GoVersion{}
	parsed3, _ := v3.Parse("1.0.0")

	runVersionComparison(t, func(self abi.GoVersion, other interfaces.Version) bool {
		return self.LessThan(other)
	}, []versionTest{
		{name: "less than", self: parsed1, other: parsed2, want: true},
		{name: "not less than", self: parsed2, other: parsed1, want: false},
		{name: "equal", self: parsed1, other: parsed3, want: false},
		{name: "wrong type", self: parsed1, other: mockVersion{}, want: false},
	})
}

func TestGreaterThan(t *testing.T) {
	t.Parallel()

	v1 := abi.GoVersion{}
	parsed1, _ := v1.Parse("1.0.0")

	v2 := abi.GoVersion{}
	parsed2, _ := v2.Parse("2.0.0")

	v3 := abi.GoVersion{}
	parsed3, _ := v3.Parse("1.0.0")

	runVersionComparison(t, func(self abi.GoVersion, other interfaces.Version) bool {
		return self.GreaterThan(other)
	}, []versionTest{
		{name: "greater than", self: parsed2, other: parsed1, want: true},
		{name: "not greater than", self: parsed1, other: parsed2, want: false},
		{name: "equal", self: parsed1, other: parsed3, want: false},
		{name: "wrong type", self: parsed1, other: mockVersion{}, want: false},
	})
}

type versionTest struct {
	name  string
	self  interfaces.Version
	other interfaces.Version
	want  bool
}

func runVersionComparison(t *testing.T, cmp func(abi.GoVersion, interfaces.Version) bool, tests []versionTest) {
	t.Helper()

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			version, ok := test.self.(abi.GoVersion)
			if !ok {
				t.Error("self is not abi.GoVersion")

				return
			}

			got := cmp(version, test.other)
			if got != test.want {
				t.Errorf("comparison() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestOriginal(t *testing.T) {
	t.Parallel()

	v := abi.GoVersion{}
	parsed, _ := v.Parse(lima.TestVersionString)

	if parsed.Original() != lima.TestVersionString {
		t.Errorf("Original() = %q, want %q", parsed.Original(), lima.TestVersionString)
	}
}

func TestVersionFactoryParse(t *testing.T) {
	t.Parallel()

	factory := abi.VersionFactory{GoVersion: abi.GoVersion{}}

	t.Run("valid version", func(t *testing.T) {
		t.Parallel()

		result, err := factory.Parse(lima.TestVersionString)
		if err != nil {
			t.Fatalf("Parse() unexpected error: %v", err)
		}

		if result.Original() != lima.TestVersionString {
			t.Errorf("Parse() = %q, want %q", result.Original(), lima.TestVersionString)
		}
	})

	t.Run("invalid version", func(t *testing.T) {
		t.Parallel()

		_, err := factory.Parse("not-a-version")
		if err == nil {
			t.Error("Parse() expected error, got nil")
		}
	})
}
