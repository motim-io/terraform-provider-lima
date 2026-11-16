package lima

import (
	"testing"
)

func TestParseSizeToGiB(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		// GiB inputs — helpers.GiBFlagValue rejects (float32 precision loss),
		// falls through to lenient formatting.
		{
			name:  "20 GiB",
			input: "20GiB",
			want:  "20",
		},
		{
			name:  "1 GiB",
			input: "1GiB",
			want:  "1",
		},
		// MiB inputs — helpers.GiBFlagValue rejects non-MiB-granular GiB,
		// falls through to lenient formatting.
		{
			name:  "1024 MiB",
			input: "1024MiB",
			want:  "1",
		},
		{
			name:  "2048 MiB",
			input: "2048MiB",
			want:  "2",
		},
		// KiB inputs — helpers.GiBFlagValue rejects, falls through to lenient.
		{
			name:  "1048576 KiB",
			input: "1048576KiB",
			want:  "1",
		},
		// Plain number — treated as GiB.
		{
			name:  "plain 8",
			input: "8",
			want:  "8",
		},
		{
			name:  "plain 0.5",
			input: "0.5",
			want:  "0.5",
		},
		// Case-insensitive fallback — lowercase.
		{
			name:  "lower gib",
			input: "20gib",
			want:  "20",
		},
		// Failure fallback — returns original.
		{
			name:  "invalid format",
			input: "not-a-size",
			want:  "not-a-size",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := parseSizeToGiB(tc.input)
			if got != tc.want {
				t.Errorf("parseSizeToGiB(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

// TestParseSizeToGiB_precisionRejection verifies that sizes rejected by
// helpers.GiBFlagValue (float32 precision loss) fall through to lenient
// formatting and still produce the correct GiB string.
func TestParseSizeToGiB_precisionRejection(t *testing.T) {
	t.Parallel()

	// These sizes are rejected by GiBFlagValue due to float32 precision
	// loss, but the lenient fallback should still produce correct values.
	tests := []struct {
		input string
		want  string
	}{
		{"3GiB", "3"},
		{"5GiB", "5"},
		{"100GiB", "100"},
		{"1000MiB", "0.9765625"},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			t.Parallel()

			got := parseSizeToGiB(tc.input)
			if got != tc.want {
				t.Errorf("parseSizeToGiB(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
