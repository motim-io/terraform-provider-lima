package lima

import (
	"testing"

	"github.com/motim/terraform-provider-lima/internal/abi"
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

// ── ApplyOverrides ContainerdMode ──────────────────────────────────────────

func TestApplyOverrides_ContainerdMode(t *testing.T) {
	t.Parallel()

	router := NewConfigRouter(ConfigRouterOptions{YAML: &abi.GoYAML{}})

	tests := []struct {
		name       string
		mode       ContainerdMode
		wantSystem *bool
		wantUser   *bool
	}{
		{
			name:       "none",
			mode:       ContainerdNone,
			wantSystem: new(false),
			wantUser:   new(false),
		},
		{
			name:       "user",
			mode:       ContainerdUser,
			wantSystem: new(false),
			wantUser:   new(true),
		},
		{
			name:       "system",
			mode:       ContainerdSystem,
			wantSystem: new(true),
			wantUser:   new(false),
		},
		{
			name:       "userPlus",
			mode:       ContainerdUserPlus,
			wantSystem: new(true),
			wantUser:   new(true),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cfg := InstanceConfig{ContainerdMode: tc.mode}
			doc := map[string]any{"cpus": 4}

			err := router.ApplyOverrides(cfg, &doc)
			if err != nil {
				t.Fatalf("ApplyOverrides() error = %v", err)
			}

			containerd, ok := doc["containerd"].(map[string]any)
			if !ok {
				t.Fatal("ApplyOverrides() did not set containerd in doc")
			}

			systemRaw, ok := containerd["system"]
			if !ok {
				t.Fatal("containerd.system not set")
			}

			system, ok := systemRaw.(bool)
			if !ok {
				t.Fatalf("containerd.system is %T, want bool", systemRaw)
			}

			if system != *tc.wantSystem {
				t.Errorf("containerd.system = %v, want %v", system, *tc.wantSystem)
			}

			userRaw, ok := containerd["user"]
			if !ok {
				t.Fatal("containerd.user not set")
			}

			user, ok := userRaw.(bool)
			if !ok {
				t.Fatalf("containerd.user is %T, want bool", userRaw)
			}

			if user != *tc.wantUser {
				t.Errorf("containerd.user = %v, want %v", user, *tc.wantUser)
			}
		})
	}
}

// ── hasImages ──────────────────────────────────────────────────────────────

func TestHasImages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		doc  map[string]any
		want bool
	}{
		{
			name: "no images key",
			doc:  map[string]any{"cpus": 4},
			want: false,
		},
		{
			name: "nil images",
			doc:  map[string]any{"images": nil},
			want: false,
		},
		{
			name: "images not a slice",
			doc:  map[string]any{"images": "not-a-slice"},
			want: false,
		},
		{
			name: "empty images slice",
			doc:  map[string]any{"images": []any{}},
			want: false,
		},
		{
			name: "image missing location",
			doc:  map[string]any{"images": []any{map[string]any{"arch": "x86_64", "digest": "sha256:abc"}}},
			want: false,
		},
		{
			name: "image missing arch",
			doc:  map[string]any{"images": []any{map[string]any{"location": "/img.qcow2", "digest": "sha256:abc"}}},
			want: false,
		},
		{
			name: "image missing digest",
			doc:  map[string]any{"images": []any{map[string]any{"location": "/img.qcow2", "arch": "x86_64"}}},
			want: false,
		},
		{
			name: "valid image",
			doc:  map[string]any{"images": []any{map[string]any{"location": "/img.qcow2", "arch": "x86_64", "digest": "sha256:abc"}}},
			want: true,
		},
		{
			name: "mixed images — one valid",
			doc: map[string]any{
				"images": []any{
					map[string]any{"location": "", "arch": ""},
					map[string]any{"location": "/img.qcow2", "arch": "x86_64", "digest": "sha256:abc"},
				},
			},
			want: true,
		},
		{
			name: "non-map element in slice",
			doc:  map[string]any{"images": []any{"not-a-map"}},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := hasImages(tc.doc)
			if got != tc.want {
				t.Errorf("hasImages() = %v, want %v", got, tc.want)
			}
		})
	}
}
