package abi_test

import (
	"testing"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/abi/interfaces"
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
			input:   "1.2.3",
			wantErr: false,
			wantVer: "1.2.3",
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
		},
		{
			name:    "empty version",
			input:   "",
			wantErr: true,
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

	testVersionComparison(t, parsed1, parsed2, parsed3, func(v abi.GoVersion, other interfaces.Version) bool {
		return v.LessThan(other)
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

	testVersionComparison(t, parsed1, parsed2, parsed3, func(v abi.GoVersion, other interfaces.Version) bool {
		return v.GreaterThan(other)
	})
}

// testVersionComparison runs common version comparison tests with the given comparison function.
func testVersionComparison(t *testing.T, parsed1, parsed2, parsed3 interfaces.Version, cmp func(abi.GoVersion, interfaces.Version) bool) {
	t.Helper()

	tests := []struct {
		name  string
		self  interfaces.Version
		other interfaces.Version
		want  bool
	}{
		{
			name:  "less than",
			self:  parsed1,
			other: parsed2,
			want:  true,
		},
		{
			name:  "not less than",
			self:  parsed2,
			other: parsed1,
			want:  false,
		},
		{
			name:  "equal",
			self:  parsed1,
			other: parsed3,
			want:  false,
		},
		{
			name:  "wrong type",
			self:  parsed1,
			other: mockVersion{},
			want:  false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			version, isGoVersion := test.self.(abi.GoVersion)
			if !isGoVersion {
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
	parsed, _ := v.Parse("1.2.3")

	if parsed.Original() != "1.2.3" {
		t.Errorf("Original() = %q, want %q", parsed.Original(), "1.2.3")
	}
}
