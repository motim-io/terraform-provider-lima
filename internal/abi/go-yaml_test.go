package abi_test

import (
	"testing"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

func TestMarshal(t *testing.T) {
	t.Parallel()

	yaml := abi.GoYAML{}

	tests := []struct {
		name  string
		input any
	}{
		{
			name:  lima.TestSimpleMapName,
			input: map[string]any{"key": lima.TestValueKey},
		},
		{
			name:  "empty map",
			input: map[string]any{},
		},
		{
			name:  "string",
			input: "hello",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data, err := yaml.Marshal(tt.input)
			if err != nil {
				t.Fatalf("Marshal() unexpected error: %v", err)
			}

			if len(data) == 0 {
				t.Error("Marshal() returned empty data")
			}
		})
	}
}

func TestUnmarshal(t *testing.T) {
	t.Parallel()

	yaml := abi.GoYAML{}

	tests := []struct {
		name    string
		input   string
		dest    any
		wantErr bool
	}{
		{
			name:    lima.TestSimpleMapName,
			input:   "key: " + lima.TestValueKey + "\n",
			dest:    &map[string]any{},
			wantErr: false,
		},
		{
			name:    "string",
			input:   "hello\n",
			dest:    new(string),
			wantErr: false,
		},
		{
			name:    "invalid yaml",
			input:   "{{invalid yaml}}",
			dest:    &map[string]any{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := yaml.Unmarshal([]byte(tt.input), tt.dest)
			if tt.wantErr {
				if err == nil {
					t.Error("Unmarshal() expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("Unmarshal() unexpected error: %v", err)
			}
		})
	}
}

func TestMarshalWithOptions(t *testing.T) {
	t.Parallel()

	yaml := abi.GoYAML{}

	data, err := yaml.MarshalWithOptions(map[string]any{"key": lima.TestValueKey}, yaml.Indent(4))
	if err != nil {
		t.Fatalf("MarshalWithOptions() error: %v", err)
	}

	if len(data) == 0 {
		t.Error("MarshalWithOptions() returned empty data")
	}
}

func TestIndent(t *testing.T) {
	t.Parallel()

	yaml := abi.GoYAML{}

	opt := yaml.Indent(4)
	if opt == nil {
		t.Error("Indent() returned nil")
	}
}

func TestUseLiteralStyleIfMultiline(t *testing.T) {
	t.Parallel()

	yaml := abi.GoYAML{}

	opt := yaml.UseLiteralStyleIfMultiline(true)
	if opt == nil {
		t.Error("UseLiteralStyleIfMultiline() returned nil")
	}
}

func TestToMapSlice(t *testing.T) {
	t.Parallel()

	yaml := abi.GoYAML{}

	tests := []struct {
		name  string
		input map[string]any
	}{
		{
			name:  lima.TestSimpleMapName,
			input: map[string]any{"b": 2, "a": 1},
		},
		{
			name:  "nested map",
			input: map[string]any{"outer": map[string]any{"inner": lima.TestValueKey}},
		},
		{
			name:  "slice",
			input: map[string]any{"items": []any{1, 2, 3}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := yaml.ToMapSlice(tt.input)
			if result == nil {
				t.Error("ToMapSlice() returned nil")
			}
		})
	}
}

func TestMarshalUnknownType(t *testing.T) {
	t.Parallel()

	yaml := abi.GoYAML{}

	_, err := yaml.Marshal(func() {})
	if err == nil {
		t.Error("Marshal() expected error for a func value, got nil")
	}
}

func TestMarshalWithOptionsUnknownType(t *testing.T) {
	t.Parallel()

	yaml := abi.GoYAML{}

	_, err := yaml.MarshalWithOptions(make(chan int))
	if err == nil {
		t.Error("MarshalWithOptions() expected error for a chan value, got nil")
	}
}
