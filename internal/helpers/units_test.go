package helpers_test

import (
	"strings"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// Shared size strings across the ParseSize/FormatSize tests.
const (
	// testSize1GiB is the canonical "1GiB" size string.
	testSize1GiB = "1GiB"
	// testSize1536MiB is 1536MiB (1.5GiB): a size that is not a whole
	// number of GiB, used by the lossless-format tests.
	testSize1536MiB = "1536MiB"
)

func TestParseSize(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := parseSizeTests()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := helpers.ParseSize(test.input)
			if test.wantErr {
				if err == nil {
					t.Error("ParseSize() expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("ParseSize() unexpected error: %v", err)
			}

			if got != test.want {
				t.Errorf("ParseSize() = %d, want %d", got, test.want)
			}
		})
	}
}

func parseSizeTests() []struct {
	name    string
	input   string
	want    int64
	wantErr bool
} {
	return []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		{"1 KiB", "1KiB", 1024, false},
		{lima.Test1MiBName, "1MiB", 1048576, false},
		{lima.Test1GiBName, "1GiB", 1073741824, false},
		{"1 TiB", "1TiB", 1099511627776, false},
		{lima.Test50GiBName, "50GiB", 53687091200, false},
		{"1 KB", "1KB", 1000, false},
		{"1 MB", "1MB", 1000000, false},
		{"1 GB", "1GB", 1000000000, false},
		{"invalid format", lima.TestInvalid, 0, true},
		{lima.TestEmptyStringName, "", 0, true},
		{"overflow EiB", "10EiB", 0, true},
		{"overflow EB", "10EB", 0, true},
	}
}

// TestParseSizeDecimalCaseInsensitive pins the A6-A1 fix (audit 2026-12-09):
// the case-insensitive regex accepts lowercase decimal suffixes like "50gb",
// but decimalBytes switched on the raw suffix, so "50gb" silently returned
// (0, nil) and created 0-byte disks. Decimal units must match
// case-insensitively, and unknown suffixes must error instead of silently
// returning zero.
func TestParseSizeDecimalCaseInsensitive(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		{"lowercase gb", "50gb", 50000000000, false},
		{"mixed-case Gb", "50Gb", 50000000000, false},
		{"uppercase GB", "50GB", 50000000000, false},
		{"lowercase mb", "50mb", 50000000, false},
		{"lowercase kb", "50kb", 50000, false},
		{"unknown suffix", "50xx", 0, true},
		// A bare number without a suffix is rejected: the size regex requires
		// a unit. This is the existing contract, pinned here so it cannot
		// drift silently (callers that accept bare numbers, like
		// parseSizeToGiB, treat them as GiB upstream).
		{"pure number without suffix", "50", 0, true},
		// A6-A1 regression: "10gb" must never return (0, nil).
		{"regression 10gb is not zero", "10gb", 10000000000, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := helpers.ParseSize(test.input)
			if test.wantErr {
				if err == nil {
					t.Error("ParseSize() expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("ParseSize() unexpected error: %v", err)
			}

			if got != test.want {
				t.Errorf("ParseSize() = %d, want %d", got, test.want)
			}
		})
	}
}

// TestDecimalBytesUnknownSuffix pins the defense-in-depth default in
// decimalBytes (audit A6-A1): an unknown unit suffix must error instead of
// silently returning zero bytes. The public ParseSize regex gates suffixes
// before they reach decimalBytes, so this branch is only reachable through
// the export hook — which is exactly the point: even if the regex is loosened
// in the future, an unknown suffix becomes an error, never a 0-byte disk.
func TestDecimalBytesUnknownSuffix(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	got, err := helpers.DecimalBytesFunc(50, "xx")
	if err == nil {
		t.Errorf("decimalBytes(50, %q) = %d, want an error for the unknown suffix", "xx", got)
	}

	if got != 0 {
		t.Errorf("decimalBytes(50, %q) = %d, want 0 alongside the error", "xx", got)
	}
}

func TestFormatSize(t *testing.T) {
	helpers.SkipTestUnit(t)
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
			want:  testSize1GiB,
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

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := helpers.FormatSize(test.input)
			if got != test.want {
				t.Errorf("FormatSize() = %q, want %q", got, test.want)
			}
		})
	}
}

// TestFormatSizeLossless pins the A6-A2 fix (audit 2026-12-09): FormatSize
// used %.0f, which rounded 1536MiB up to "2GiB". State then disagreed with
// the configuration, and the grow-only modifier reported a false "Size
// Cannot Shrink" for an unchanged disk. The formatter must pick the largest
// exactly representable IEC unit so ParseSize(FormatSize(n)) == n.
func TestFormatSizeLossless(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	const (
		mib = 1024 * 1024
		gib = 1024 * mib
		// 1.5GiB in bytes — the size %.0f used to round up to "2GiB".
		oneFiveGiB = 1536 * mib
	)

	tests := []struct {
		name  string
		bytes int64
		want  string
	}{
		{"1.5GiB in bytes", oneFiveGiB, testSize1536MiB},
		{testSize1536MiB, 1536 * mib, testSize1536MiB},
		{"20480MiB", 20480 * mib, "20GiB"},
		{lima.Test1GiBName, gib, testSize1GiB},
		{"500MiB", 500 * mib, "500MiB"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := helpers.FormatSize(test.bytes)
			if got != test.want {
				t.Errorf("FormatSize(%d) = %q, want %q", test.bytes, got, test.want)
			}

			roundTrip, err := helpers.ParseSize(got)
			if err != nil {
				t.Fatalf("ParseSize(%q) unexpected error: %v", got, err)
			}

			if roundTrip != test.bytes {
				t.Errorf("ParseSize(FormatSize(%d)) = %d, want %d (lossy round-trip)",
					test.bytes, roundTrip, test.bytes)
			}
		})
	}

	// Explicit A6-A2 regression: 1536MiB must not round up to "2GiB".
	if got := helpers.FormatSize(1536 * mib); got == "2GiB" {
		t.Errorf("FormatSize(%s) = %q, want a lossless representation", testSize1536MiB, got)
	}
}

// gibFlagValueTests defines test cases for GiBFlagValue.
func gibFlagValueTests() []struct {
	name    string
	bytes   int64
	want    string
	wantErr bool
} {
	return []struct {
		name    string
		bytes   int64
		want    string
		wantErr bool
	}{
		{
			name:    "1 GiB",
			bytes:   1073741824,
			want:    "1",
			wantErr: false,
		},
		{
			name:    "50 GiB",
			bytes:   53687091200,
			want:    "50",
			wantErr: false,
		},
		{
			name:    "1 MiB",
			bytes:   1048576,
			want:    "0.0009765625",
			wantErr: false,
		},
		{
			name:    "zero",
			bytes:   0,
			want:    "",
			wantErr: true,
		},
		{
			name:    "negative",
			bytes:   -1,
			want:    "",
			wantErr: true,
		},
	}
}

func TestGiBFlagValue(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := gibFlagValueTests()

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := helpers.GiBFlagValue(test.bytes)
			if test.wantErr {
				if err == nil {
					t.Error("GiBFlagValue() expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("GiBFlagValue() unexpected error: %v", err)
			}

			if got != test.want {
				t.Errorf("GiBFlagValue() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestDeepCopy(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name  string
		input any
	}{
		{
			name:  "map",
			input: map[string]any{lima.TestKey: lima.TestValueKey},
		},
		{
			name:  "nested map",
			input: map[string]any{"outer": map[string]any{"inner": lima.TestValueKey}},
		},
		{
			name:  "slice",
			input: []any{1, 2, 3},
		},
		{
			name:  "nested slice",
			input: []any{map[string]any{lima.TestKey: lima.TestValueKey}, 2},
		},
		{
			name:  "scalar",
			input: lima.TestString,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result := helpers.DeepCopy(test.input)
			if result == nil {
				t.Error("DeepCopy() returned nil")
			}
		})
	}
}

func TestFilterZeroValues(t *testing.T) {
	helpers.SkipTestUnit(t)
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

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result := helpers.FilterZeroValues(test.input)
			if len(result) != test.want {
				t.Errorf("FilterZeroValues() length = %d, want %d", len(result), test.want)
			}
		})
	}
}

func TestIsZero(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := isZeroTests()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := helpers.IsZero(test.input)
			if got != test.want {
				t.Errorf("IsZero(%v) = %v, want %v", test.input, got, test.want)
			}
		})
	}
}

func isZeroTests() []struct {
	name  string
	input any
	want  bool
} {
	return []struct {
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
			input: lima.TestHello,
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
}

func TestSortedMap(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name  string
		input map[string]string
		want  []string
	}{
		{
			name:  lima.TestEmpty,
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

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := helpers.SortedMap(test.input)
			if len(got) != len(test.want) {
				t.Errorf("SortedMap() length = %d, want %d", len(got), len(test.want))

				return
			}

			for i, w := range test.want {
				if got[i] != w {
					t.Errorf("SortedMap()[%d] = %q, want %q", i, got[i], w)
				}
			}
		})
	}
}

func TestParseSizeLargeIECUnits(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		{"1 PiB", "1PiB", 1125899906842624, false},
		{"2 EiB", "2EiB", 2305843009213693952, false},
		{"overflow GiB", "1000000000000GiB", 0, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := helpers.ParseSize(test.input)
			if test.wantErr {
				if err == nil {
					t.Error("ParseSize() expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("ParseSize() unexpected error: %v", err)
			}

			if got != test.want {
				t.Errorf("ParseSize() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestParseSizeLargeDecimalUnits(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		{"1 TB", "1TB", 1000000000000, false},
		{"1 PB", "1PB", 1000000000000000, false},
		{"2 EB", "2EB", 2000000000000000000, false},
		{"overflow GB", "10000000000GB", 0, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := helpers.ParseSize(test.input)
			if test.wantErr {
				if err == nil {
					t.Error("ParseSize() expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("ParseSize() unexpected error: %v", err)
			}

			if got != test.want {
				t.Errorf("ParseSize() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestGiBFlagValueNotRepresentable(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name  string
		bytes int64
	}{
		{"1 TiB plus 1 KiB", 1<<40 + 1<<10},
		{"1 TiB plus 1 byte", 1<<40 + 1},
		{"16 TiB plus 1 MiB", 1<<44 + 1<<20},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := helpers.GiBFlagValue(test.bytes)
			if err == nil {
				t.Error("GiBFlagValue() expected error, got nil")
			}
		})
	}
}

func TestParseSizeParseFloatError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// A 400-digit mantissa overflows float64; ParseFloat returns an error
	// ("value out of range") and ParseSize must surface it.
	got, err := helpers.ParseSize(strings.Repeat("9", 400) + "GB")
	if err == nil {
		t.Fatal("ParseSize() expected error for out-of-range float, got nil")
	}

	if got != 0 {
		t.Errorf("ParseSize() = %d, want 0", got)
	}

	if !strings.Contains(err.Error(), "parse size value") {
		t.Errorf("ParseSize() error = %q, want substring %q", err.Error(), "parse size value")
	}
}
