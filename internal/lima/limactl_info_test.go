package lima_test

import (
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

	tests := []struct {
		name    string
		input   string
		wantErr bool
		errType string
	}{
		{
			name: "valid output",
			input: helpers.TestHostInfoJSON(testLimaVersion, testLimaHome,
				[]string{testVMTypeQEMU, testVMTypeVZ}, testHostOS, testHostArch,
				map[string]string{"default": testDefaultImage}),
			wantErr: false,
			errType: "",
		},
		{
			name:    "empty version field",
			input:   helpers.TestHostInfoJSON("", testLimaHome, []string{testVMTypeQEMU}, testHostOS, testHostArch, nil),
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

			_, err := lima.ParseHostInfoFunc(strings.NewReader(testCase.input))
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

// ── Controller Info ──────────────────────────────────────────────────────────

func TestControllerInfo(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	infoJSON := helpers.TestHostInfoJSON(testLimaVersion, testLimaHome,
		[]string{testVMTypeQEMU, testVMTypeVZ}, testHostOS, testHostArch,
		map[string]string{testInfoTemplateName: testUbuntuImage})
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		lima.TestInfoCommand: infoJSON,
	})

	client := lima.Controller{
		Path:          fakeLimactl,
		Home:          tmpDir,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		Environment:   nil,
		VersionParser: testVersionFactory(),
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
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
		Path:          fakeLimactl,
		Home:          tmpDir,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		Environment:   nil,
		VersionParser: testVersionFactory(),
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	_, err := client.Info(t.Context())
	if err == nil {
		t.Fatal("Info() expected error for failing limactl, got nil")
	}
}
