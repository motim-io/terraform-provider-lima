package lima_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

const (
	testVMTypeQEMU       = "qemu"
	testVMTypeVZ         = "vz"
	testHostArch         = "aarch64"
	testHostOS           = "macOS"
	testLimaHome         = "/Users/test/.lima"
	testLimaVersion      = "2.2.1"
	testInfoTemplateName = "ubuntu"
	testUbuntuImage      = "https://example.com/ubuntu"
	testK0sImage         = "https://example.com/k0s"
	testDefaultImage     = "https://example.com"
	testCompositionImage = "https://example.com/_composition"
	testUserImage        = "https://example.com/_user"
	testInternalImage    = "https://example.com/_internal"
)

// hostInfoJSON builds a HostInfo JSON string for tests.
func hostInfoJSON(version, limaHome string, vmTypes []string,
	hostOS, hostArch string, images map[string]string,
) string {
	var builder strings.Builder

	fmt.Fprintf(&builder, `{"version":%s,"limaHome":%s,"vmTypes":%s,"hostOs":%s,"hostArch":%s,"templates":[`,
		strconv.Quote(version),
		strconv.Quote(limaHome),
		marshalStringSlice(vmTypes),
		strconv.Quote(hostOS),
		strconv.Quote(hostArch),
	)

	for name, img := range images {
		fmt.Fprintf(&builder, `{"name":%s,"location":%s}`,
			strconv.Quote(name),
			strconv.Quote(img),
		)

		break
	}

	builder.WriteString(`]}`)

	return builder.String()
}

// marshalStringSlice builds a JSON array of quoted strings.
func marshalStringSlice(s []string) string {
	var builder strings.Builder

	builder.WriteString("[")

	for i, v := range s {
		if i > 0 {
			builder.WriteString(",")
		}

		builder.WriteString(strconv.Quote(v))
	}

	builder.WriteString("]")

	return builder.String()
}

// ── ParseHostInfo ────────────────────────────────────────────────────────────

func TestParseHostInfo(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		wantErr bool
		errType string
	}{
		{
			name: "valid output",
			input: hostInfoJSON(testLimaVersion, testLimaHome,
				[]string{testVMTypeQEMU, testVMTypeVZ}, testHostOS, testHostArch,
				map[string]string{"default": testDefaultImage}),
			wantErr: false,
			errType: "",
		},
		{
			name:    "empty version field",
			input:   hostInfoJSON("", testLimaHome, []string{testVMTypeQEMU}, testHostOS, testHostArch, nil),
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
		Version:  testLimaVersion,
		LimaHome: testLimaHome,
		VMTypes:  []string{testVMTypeQEMU, testVMTypeVZ},
		HostOS:   testHostOS,
		HostArch: testHostArch,
		Templates: []lima.TemplateInfo{
			{Name: testInfoTemplateName, Location: testUbuntuImage},
			{Name: "_composition", Location: testCompositionImage},
			{Name: "k0s", Location: testK0sImage},
			{Name: "_user", Location: testUserImage},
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
		Version:  testLimaVersion,
		LimaHome: testLimaHome,
		VMTypes:  []string{testVMTypeQEMU},
		HostOS:   testHostOS,
		HostArch: testHostArch,
		Templates: []lima.TemplateInfo{
			{Name: testInfoTemplateName, Location: testUbuntuImage},
			{Name: "_internal", Location: testInternalImage},
			{Name: "k0s", Location: testK0sImage},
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
	infoJSON := hostInfoJSON(testLimaVersion, testLimaHome,
		[]string{testVMTypeQEMU, testVMTypeVZ}, testHostOS, testHostArch,
		map[string]string{testInfoTemplateName: testUbuntuImage})
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"info": infoJSON,
	})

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

func TestControllerInfo_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
	}

	_, err := client.Info(t.Context())
	if err == nil {
		t.Fatal("Info() expected error for failing limactl, got nil")
	}
}
