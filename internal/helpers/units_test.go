package helpers

import (
	"testing"
)

func TestParseSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		{
			name:  "1 KiB",
			input: "1KiB",
			want:  1024,
		},
		{
			name:  "1 MiB",
			input: "1MiB",
			want:  1048576,
		},
		{
			name:  "1 GiB",
			input: "1GiB",
			want:  1073741824,
		},
		{
			name:  "1 TiB",
			input: "1TiB",
			want:  1099511627776,
		},
		{
			name:  "50 GiB",
			input: "50GiB",
			want:  53687091200,
		},
		{
			name:  "1 KB",
			input: "1KB",
			want:  1000,
		},
		{
			name:  "1 MB",
			input: "1MB",
			want:  1000000,
		},
		{
			name:  "1 GB",
			input: "1GB",
			want:  1000000000,
		},
		{
			name:    "invalid format",
			input:   "invalid",
			wantErr: true,
		},
		{
			name:    "empty string",
			input:   "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseSize(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Error("ParseSize() expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("ParseSize() unexpected error: %v", err)
			}

			if got != tt.want {
				t.Errorf("ParseSize() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestFormatSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input int64
		want  string
	}{
		{
			name:  "zero",
			input: 0,
			want:  "0B",
		},
		{
			name:  "1 KiB",
			input: 1024,
			want:  "1KiB",
		},
		{
			name:  "1 MiB",
			input: 1048576,
			want:  "1MiB",
		},
		{
			name:  "1 GiB",
			input: 1073741824,
			want:  "1GiB",
		},
		{
			name:  "1 TiB",
			input: 1099511627776,
			want:  "1TiB",
		},
		{
			name:  "50 GiB",
			input: 53687091200,
			want:  "50GiB",
		},
		{
			name:  "bytes",
			input: 500,
			want:  "500B",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := FormatSize(tt.input)
			if got != tt.want {
				t.Errorf("FormatSize() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBytesToGiB(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input int64
		want  float64
	}{
		{
			name:  "zero",
			input: 0,
			want:  0,
		},
		{
			name:  "1 GiB",
			input: 1073741824,
			want:  1,
		},
		{
			name:  "50 GiB",
			input: 53687091200,
			want:  50,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := BytesToGiB(tt.input)
			if got != tt.want {
				t.Errorf("BytesToGiB() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGiBToBytes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input float64
		want  int64
	}{
		{
			name:  "zero",
			input: 0,
			want:  0,
		},
		{
			name:  "1 GiB",
			input: 1,
			want:  1073741824,
		},
		{
			name:  "50 GiB",
			input: 50,
			want:  53687091200,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := GibToBytes(tt.input)
			if got != tt.want {
				t.Errorf("GiBToBytes() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestGiBFlagValue(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		bytes   int64
		want    string
		wantErr bool
	}{
		{
			name:  "1 GiB",
			bytes: 1073741824,
			want:  "1",
		},
		{
			name:  "50 GiB",
			bytes: 53687091200,
			want:  "50",
		},
		{
			name:  "1 MiB",
			bytes: 1048576,
			want:  "0.0009765625",
		},
		{
			name:    "zero",
			bytes:   0,
			wantErr: true,
		},
		{
			name:    "negative",
			bytes:   -1,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := GiBFlagValue(tt.bytes)
			if tt.wantErr {
				if err == nil {
					t.Error("GiBFlagValue() expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("GiBFlagValue() unexpected error: %v", err)
			}

			if got != tt.want {
				t.Errorf("GiBFlagValue() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDeepCopy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input any
	}{
		{
			name:  "map",
			input: map[string]any{"key": "value"},
		},
		{
			name:  "nested map",
			input: map[string]any{"outer": map[string]any{"inner": "value"}},
		},
		{
			name:  "slice",
			input: []any{1, 2, 3},
		},
		{
			name:  "nested slice",
			input: []any{map[string]any{"key": "value"}, 2},
		},
		{
			name:  "scalar",
			input: "string",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := DeepCopy(tt.input)
			if result == nil {
				t.Error("DeepCopy() returned nil")
			}
		})
	}
}

func TestFilterZeroValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input map[string]any
		want  int
	}{
		{
			name:  "empty map",
			input: map[string]any{},
			want:  0,
		},
		{
			name:  "all non-zero",
			input: map[string]any{"a": 1, "b": 2},
			want:  2,
		},
		{
			name:  "with zero values",
			input: map[string]any{"a": 1, "b": "", "c": 0},
			want:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := FilterZeroValues(tt.input)
			if len(result) != tt.want {
				t.Errorf("FilterZeroValues() length = %d, want %d", len(result), tt.want)
			}
		})
	}
}

func TestIsZero(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input any
		want  bool
	}{
		{
			name:  "nil",
			input: nil,
			want:  true,
		},
		{
			name:  "empty string",
			input: "",
			want:  true,
		},
		{
			name:  "zero int",
			input: 0,
			want:  true,
		},
		{
			name:  "empty map",
			input: map[string]any{},
			want:  true,
		},
		{
			name:  "empty slice",
			input: []any{},
			want:  true,
		},
		{
			name:  "non-empty string",
			input: "hello",
			want:  false,
		},
		{
			name:  "non-zero int",
			input: 42,
			want:  false,
		},
		{
			name:  "non-empty map",
			input: map[string]any{"key": "value"},
			want:  false,
		},
		{
			name:  "non-empty slice",
			input: []any{1, 2, 3},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := IsZero(tt.input)
			if got != tt.want {
				t.Errorf("IsZero(%v) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestHashDocument(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input []byte
		want  string
	}{
		{
			name:  "empty",
			input: []byte{},
			want:  "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		},
		{
			name:  "hello",
			input: []byte("hello"),
			want:  "sha256:2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := HashDocument(tt.input)
			if got != tt.want {
				t.Errorf("HashDocument() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSortedMap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input map[string]string
		want  []string
	}{
		{
			name:  "empty",
			input: map[string]string{},
			want:  nil,
		},
		{
			name:  "sorted",
			input: map[string]string{"b": "2", "a": "1"},
			want:  []string{"a=1", "b=2"},
		},
		{
			name:  "single",
			input: map[string]string{"key": "value"},
			want:  []string{"key=value"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := SortedMap(tt.input)
			if len(got) != len(tt.want) {
				t.Errorf("SortedMap() length = %d, want %d", len(got), len(tt.want))

				return
			}

			for i, w := range tt.want {
				if got[i] != w {
					t.Errorf("SortedMap()[%d] = %q, want %q", i, got[i], w)
				}
			}
		})
	}
}

func TestImageLocations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		images   []struct{ Location string }
		location func(struct{ Location string }) string
		want     []string
	}{
		{
			name:     "empty",
			images:   []struct{ Location string }{},
			location: func(s struct{ Location string }) string { return s.Location },
			want:     []string{},
		},
		{
			name: "mixed",
			images: []struct{ Location string }{
				{Location: "url1"},
				{Location: ""},
				{Location: "url2"},
			},
			location: func(s struct{ Location string }) string { return s.Location },
			want:     []string{"url1", "url2"},
		},
		{
			name: "all empty",
			images: []struct{ Location string }{
				{Location: ""},
				{Location: ""},
			},
			location: func(s struct{ Location string }) string { return s.Location },
			want:     []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := ImageLocations(tt.images, tt.location)
			if len(got) != len(tt.want) {
				t.Errorf("ImageLocations() length = %d, want %d", len(got), len(tt.want))

				return
			}

			for i, w := range tt.want {
				if got[i] != w {
					t.Errorf("ImageLocations()[%d] = %q, want %q", i, got[i], w)
				}
			}
		})
	}
}
