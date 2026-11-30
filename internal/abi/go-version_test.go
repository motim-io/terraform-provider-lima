package abi_test

import (
	"testing"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/abi/interfaces"
)

// mockVersion is a mock implementation of interfaces.Version for testing wrong-type cases.
type mockVersion struct{}

func (mockVersion) LessThan(other interfaces.Version) bool    { return false }
func (mockVersion) GreaterThan(other interfaces.Version) bool { return false }
func (mockVersion) Original() string                          { return "mock" }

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

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			v := abi.GoVersion{}

			result, err := v.Parse(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Error("Parse() expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("Parse() unexpected error: %v", err)
			}

			if result.Original() != tt.wantVer {
				t.Errorf("Parse() = %q, want %q", result.Original(), tt.wantVer)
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

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			v, ok := tt.self.(abi.GoVersion)
			if !ok {
				t.Error("self is not abi.GoVersion")

				return
			}

			got := v.LessThan(tt.other)
			if got != tt.want {
				t.Errorf("LessThan() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGreaterThan(t *testing.T) {
	t.Parallel()

	v1 := abi.GoVersion{}
	parsed1, _ := v1.Parse("1.0.0")

	v2 := abi.GoVersion{}
	parsed2, _ := v2.Parse("2.0.0")

	v3 := abi.GoVersion{}
	parsed3, _ := v3.Parse("1.0.0")

	tests := []struct {
		name  string
		self  interfaces.Version
		other interfaces.Version
		want  bool
	}{
		{
			name:  "greater than",
			self:  parsed2,
			other: parsed1,
			want:  true,
		},
		{
			name:  "not greater than",
			self:  parsed1,
			other: parsed2,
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

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			v, ok := tt.self.(abi.GoVersion)
			if !ok {
				t.Error("self is not abi.GoVersion")

				return
			}

			got := v.GreaterThan(tt.other)
			if got != tt.want {
				t.Errorf("GreaterThan() = %v, want %v", got, tt.want)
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
