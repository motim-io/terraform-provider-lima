package lima_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// ── ParseHostInfo ────────────────────────────────────────────────────────────

func TestParseHostInfo(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	validJSON := `{"version":"2.2.1","limaHome":"/Users/test/.lima",` +
		`"vmTypes":["qemu","vz"],"hostOs":"macOS","hostArch":"aarch64",` +
		`"templates":[{"name":"default","location":"https://example.com"}]}`

	emptyVersionJSON := `{"version":"","limaHome":"/Users/test/.lima",` +
		`"vmTypes":["qemu"],"hostOs":"macOS","hostArch":"aarch64","templates":[]}`

	tests := []struct {
		name    string
		input   string
		wantErr bool
		errType string
	}{
		{
			name:    "valid output",
			input:   validJSON,
			wantErr: false,
			errType: "",
		},
		{
			name:    "empty version field",
			input:   emptyVersionJSON,
			wantErr: true,
			errType: "missing version field",
		},
		{
			name:    "invalid JSON",
			input:   `not json`,
			wantErr: true,
			errType: "parsing limactl info output",
		},
		{
			name:    "empty input",
			input:   `{}`,
			wantErr: true,
			errType: "missing version field",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := lima.ParseHostInfo(strings.NewReader(testCase.input))
			if (err != nil) != testCase.wantErr {
				t.Errorf("ParseHostInfo() error = %v, wantErr %v", err, testCase.wantErr)
			}

			if testCase.wantErr && testCase.errType != "" && err != nil {
				if !strings.Contains(err.Error(), testCase.errType) {
					t.Errorf("ParseHostInfo() error = %v, want error containing %q", err, testCase.errType)
				}
			}
		})
	}
}

// ── HostInfo UserTemplates ───────────────────────────────────────────────────

func TestHostInfoUserTemplates(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	host := lima.HostInfo{
		Version:  "2.2.1",
		LimaHome: "/Users/test/.lima",
		VMTypes:  []string{"qemu", "vz"},
		HostOS:   "macOS",
		HostArch: "aarch64",
		Templates: []lima.TemplateInfo{
			{Name: "ubuntu", Location: "https://example.com/ubuntu"},
			{Name: "_composition", Location: "https://example.com/_composition"},
			{Name: "k0s", Location: "https://example.com/k0s"},
			{Name: "_user", Location: "https://example.com/_user"},
		},
	}

	userTemplates := host.UserTemplates()

	if len(userTemplates) != 2 {
		t.Errorf("UserTemplates() returned %d templates, want 2", len(userTemplates))
	}

	for _, tmpl := range userTemplates {
		if strings.HasPrefix(tmpl.Name, "_") {
			t.Errorf("UserTemplates() returned template with underscore prefix: %q", tmpl.Name)
		}
	}
}

// ── HostInfo TemplateNames ───────────────────────────────────────────────────

func TestHostInfoTemplateNames(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	host := lima.HostInfo{
		Version:  "2.2.1",
		LimaHome: "/Users/test/.lima",
		VMTypes:  []string{"qemu"},
		HostOS:   "macOS",
		HostArch: "aarch64",
		Templates: []lima.TemplateInfo{
			{Name: "ubuntu", Location: "https://example.com/ubuntu"},
			{Name: "_internal", Location: "https://example.com/_internal"},
			{Name: "k0s", Location: "https://example.com/k0s"},
		},
	}

	names := host.TemplateNames()

	if len(names) != 2 {
		t.Errorf("TemplateNames() returned %d names, want 2", len(names))
	}

	for _, name := range names {
		if strings.HasPrefix(name, "_") {
			t.Errorf("TemplateNames() returned name with underscore prefix: %q", name)
		}
	}
}

// ── Controller Info ──────────────────────────────────────────────────────────

func TestControllerInfo(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := createFakeLimactlInfo(t, tmpDir)

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
	}

	info, err := client.Info(t.Context())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	if info.Version == "" {
		t.Error("Info() returned empty version")
	}
}

func createFakeLimactlInfo(t *testing.T, tmpDir string) string {
	t.Helper()

	binary := filepath.Join(tmpDir, "limactl")
	versionJSON := `{"version":"2.2.1","limaHome":"/Users/test/.lima",` +
		`"vmTypes":["qemu","vz"],"hostOs":"macOS","hostArch":"aarch64",` +
		`"templates":[{"name":"ubuntu","location":"https://example.com/ubuntu"}]}`
	script := `#!/bin/sh
if [ "$1" = "info" ]; then
	echo '` + versionJSON + `'
	exit 0
fi
exit 0
`
	//nolint:gosec // test executable script with execute permissions
	writeErr := os.WriteFile(binary, []byte(script), 0o755)
	if writeErr != nil {
		t.Fatalf("failed to create fake limactl: %v", writeErr)
	}

	return binary
}
