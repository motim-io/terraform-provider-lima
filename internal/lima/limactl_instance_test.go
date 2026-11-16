package lima_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// ── CreateInstance ───────────────────────────────────────────────────────────

func TestCreateInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testSubCommandCreate: "instance created",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	resolved := &lima.ResolvedConfig{
		RequiredFlags: []string{"--cpus=2", "--memory=4"},
		YAML:          []byte("test config"), Hash: testConfigHash,
	}

	err := client.CreateInstance(t.Context(), "test-instance", resolved)
	if err != nil {
		t.Fatalf("CreateInstance() error = %v", err)
	}
}

func TestCreateInstance_NoConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testSubCommandCreate: "instance created",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	err := client.CreateInstance(t.Context(), "test-instance", nil)
	if err == nil {
		t.Fatal("CreateInstance() expected error for nil config, got nil")
	}

	if !errors.Is(err, lima.ErrCreateInstanceRequiresConfig) {
		t.Errorf("CreateInstance() error = %v, want ErrCreateInstanceRequiresConfig", err)
	}
}

func TestCreateInstance_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	resolved := &lima.ResolvedConfig{
		RequiredFlags: []string{"--cpus=2"},
		YAML:          []byte("config"), Hash: testConfigHash,
	}

	err := client.CreateInstance(t.Context(), "test-instance", resolved)
	if err == nil {
		t.Fatal("CreateInstance() expected error for failing limactl, got nil")
	}
}

// ── IsInstanceProtected ─────────────────────────────────────────────────────

func TestIsInstanceProtected(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "ErrInstanceProtected sentinel",
			err:  lima.ErrInstanceProtected,
			want: true,
		},
		{
			name: "CommandError with protected",
			err: &lima.CommandError{
				Binary:   testLimactlBinary,
				Stdout:   "",
				Args:     []string{"delete", "vm"},
				ExitCode: 1,
				Stderr:   `time="2026-07-27T07:54:14+02:00" level=fatal msg="instance is protected"`,
				Cause:    errTestExit,
			},
			want: true,
		},
		{
			name: testErrUnrelated,
			err:  errTestSomething,
			want: false,
		},
		{
			name: testErrNil,
			err:  nil,
			want: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := lima.IsInstanceProtected(testCase.err)
			if got != testCase.want {
				t.Errorf("IsInstanceProtected() = %v, want %v", got, testCase.want)
			}
		})
	}
}

// ── StartInstance ────────────────────────────────────────────────────────────

func TestStartInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"start": "instance started",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	err := client.StartInstance(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("StartInstance() error = %v", err)
	}
}

// ── StopInstance ─────────────────────────────────────────────────────────────

func TestStopInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"stop": "instance stopped",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	err := client.StopInstance(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("StopInstance() error = %v", err)
	}
}

// ── EditInstance ─────────────────────────────────────────────────────────────

func TestEditInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"edit": "instance edited",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	resolved := &lima.ResolvedConfig{
		RequiredFlags: []string{"--cpus=4"},
		YAML:          []byte("edited config"), Hash: testConfigHash,
	}

	err := client.EditInstance(t.Context(), "test-instance", resolved)
	if err != nil {
		t.Fatalf("EditInstance() error = %v", err)
	}
}

func TestEditInstance_NoConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"edit": "instance edited",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	err := client.EditInstance(t.Context(), "test-instance", nil)
	if err != nil {
		t.Fatalf("EditInstance() error = %v", err)
	}
}

// ── DeleteInstance ───────────────────────────────────────────────────────────

func TestDeleteInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"delete": "instance deleted",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	err := client.DeleteInstance(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("DeleteInstance() error = %v", err)
	}
}

// ── EnableAutostart ──────────────────────────────────────────────────────────

func TestEnableAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"autostart": "autostart enabled",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	err := client.EnableAutostart(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("EnableAutostart() error = %v", err)
	}
}

// ── DisableAutostart ─────────────────────────────────────────────────────────

func TestDisableAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"autostart": "autostart disabled",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	err := client.DisableAutostart(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("DisableAutostart() error = %v", err)
	}
}

// ── RenameInstance ───────────────────────────────────────────────────────────

func TestRenameInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"rename": "instance renamed",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	err := client.RenameInstance(t.Context(), "old-name", "new-name")
	if err != nil {
		t.Fatalf("RenameInstance() error = %v", err)
	}
}

// ── CloneInstance ────────────────────────────────────────────────────────────

func TestCloneInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testSubCommandCreate: "instance cloned",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	err := client.CloneInstance(t.Context(), "source-instance", "clone-name", nil)
	if err != nil {
		t.Fatalf("CloneInstance() error = %v", err)
	}
}

func TestCloneInstance_WithConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testSubCommandCreate: "instance cloned",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	resolved := &lima.ResolvedConfig{
		RequiredFlags: []string{"--cpus=8"},
		YAML:          []byte("cloned config"), Hash: testConfigHash,
	}

	err := client.CloneInstance(t.Context(), "source-instance", "clone-name", resolved)
	if err != nil {
		t.Fatalf("CloneInstance() error = %v", err)
	}
}

// ── ProtectInstance ──────────────────────────────────────────────────────────

func TestProtectInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"protect": "instance protected",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	err := client.ProtectInstance(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("ProtectInstance() error = %v", err)
	}
}

// ── UnprotectInstance ────────────────────────────────────────────────────────

func TestUnprotectInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"unprotect": "instance unprotected",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	err := client.UnprotectInstance(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("UnprotectInstance() error = %v", err)
	}
}

// ── ListInstance ─────────────────────────────────────────────────────────────

func TestListInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	instanceJSON := `{` +
		`"name":"test-instance","status":"running","dir":"/Users/test/.lima/test-instance",` +
		`"vmType":"qemu","arch":"aarch64","cpus":4,"memory":8589934592,` +
		`"disk":107374182400,"sshAddress":"192.168.56.1","sshConfigFile":"",` +
		`"sshLocalPort":5522,"protected":false,"limaVersion":"2.2.1"}`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: instanceJSON,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	inst, err := client.ListInstance(t.Context(), "test-instance")
	if err != nil {
		t.Fatalf("ListInstance() error = %v", err)
	}

	if inst.Name != "test-instance" {
		t.Errorf("ListInstance() name = %q, want %q", inst.Name, "test-instance")
	}

	if inst.Status != "running" {
		t.Errorf("ListInstance() status = %q, want %q", inst.Status, "running")
	}
}

func TestListInstance_NotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: "",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	_, err := client.ListInstance(t.Context(), "nonexistent")
	if err == nil {
		t.Fatal("ListInstance() expected error for nonexistent instance, got nil")
	}

	if !errors.Is(err, lima.ErrInstanceNotFound) {
		t.Errorf("ListInstance() error = %v, want ErrInstanceNotFound", err)
	}
}

func TestListInstance_InvalidJSON(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: `not valid json {`,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	_, err := client.ListInstance(t.Context(), "test-instance")
	if err == nil {
		t.Fatal("ListInstance() expected error for invalid JSON, got nil")
	}

	if !strings.Contains(err.Error(), "parse Limactl list output") {
		t.Errorf("ListInstance() error = %v, want error containing 'parse Limactl list output'", err)
	}
}

func TestListInstance_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	_, err := client.ListInstance(t.Context(), "test-instance")
	if err == nil {
		t.Fatal("ListInstance() expected error for failing limactl, got nil")
	}
}

// ── ListAllInstances ─────────────────────────────────────────────────────────

func TestListAllInstances(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	instancesJSON := `{"name":"vm1","status":"running","dir":"/Users/test/.lima/vm1",` +
		`"vmType":"qemu","arch":"aarch64","cpus":2,"memory":4294967296,` +
		`"disk":53687091200,"sshAddress":"192.168.56.2","sshConfigFile":"",` +
		`"protected":false,"limaVersion":"2.2.1"}` + "\n" +
		`{"name":"vm2","status":"stopped","dir":"/Users/test/.lima/vm2",` +
		`"vmType":"vz","arch":"aarch64","cpus":4,"memory":8589934592,` +
		`"disk":107374182400,"sshAddress":"192.168.56.3","sshConfigFile":"",` +
		`"protected":true,"limaVersion":"2.2.1"}`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: instancesJSON,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	instances, err := client.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(instances) != 2 {
		t.Fatalf("ListAllInstances() returned %d instances, want 2", len(instances))
	}

	if instances[0].Name != "vm1" {
		t.Errorf("instances[0].Name = %q, want %q", instances[0].Name, "vm1")
	}

	if instances[1].Name != "vm2" {
		t.Errorf("instances[1].Name = %q, want %q", instances[1].Name, "vm2")
	}

	if instances[1].Protected != true {
		t.Errorf("instances[1].Protected = %v, want true", instances[1].Protected)
	}
}

func TestListAllInstances_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: "",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	instances, err := client.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(instances) != 0 {
		t.Errorf("ListAllInstances() returned %d instances, want 0", len(instances))
	}
}

func TestListAllInstances_InvalidJSON(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: `not valid json {`,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	_, err := client.ListAllInstances(t.Context())
	if err == nil {
		t.Fatal("ListAllInstances() expected error for invalid JSON, got nil")
	}

	if !strings.Contains(err.Error(), "parse Limactl list output") {
		t.Errorf("ListAllInstances() error = %v, want error containing 'parse Limactl list output'", err)
	}
}

func TestListAllInstances_EmptyLines(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testListJSONKey: `{"name":"a","status":"running"}

{"name":"b","status":"stopped"}` + "\n",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	instances, err := client.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(instances) != 2 {
		t.Errorf("ListAllInstances() returned %d instances, want 2", len(instances))
	}

	if instances[0].Name != "a" || instances[1].Name != "b" {
		t.Errorf("ListAllInstances() names = %v, want [a b]", []string{instances[0].Name, instances[1].Name})
	}
}

// ── ListAllInstances Error ───────────────────────────────────────────────────

func TestListAllInstances_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	_, err := client.ListAllInstances(t.Context())
	if err == nil {
		t.Fatal("ListAllInstances() expected error for failing limactl, got nil")
	}
}

// newTestInstance returns a fully-specified lima.Instance for test use.
func newTestInstance(config json.RawMessage) lima.Instance {
	return lima.Instance{
		Name:                  "test-instance",
		Hostname:              "",
		Status:                "",
		Dir:                   "",
		Type:                  lima.InstanceTypeQEMU,
		Arch:                  lima.ArchAARCH64,
		CPUs:                  0,
		Memory:                0,
		Disk:                  0,
		SSHAddress:            "",
		SSHConfigFile:         "",
		SSHLocalPort:          nil,
		AutoStartedIdentifier: nil,
		AdditionalDisks:       nil,
		Protected:             false,
		LimaVersion:           "",
		Param:                 nil,
		DriverPID:             nil,
		HostAgentPID:          nil,
		Errors:                nil,
		Message:               "",
		Networks:              nil,
		Config:                config,
	}
}

// runImageLocationsTest executes the shared ImageLocations test logic.
func runImageLocationsTest(t *testing.T, got []string, want []string) {
	t.Helper()

	if len(got) != len(want) {
		t.Errorf("ImageLocations() returned %d locations, want %d", len(got), len(want))

		return
	}

	for i := 0; i < len(got) && i < len(want); i++ {
		if got[i] != want[i] {
			t.Errorf("ImageLocations()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// ── Template.ImageLocations ─────────────────────────────────────────────────

func TestTemplateImageLocations(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("multiple images", testTemplateImageLocationsMultiple)
	t.Run("empty images", testTemplateImageLocationsEmpty)
	t.Run("nil images", testTemplateImageLocationsNil)
}

func testTemplateImageLocationsMultiple(t *testing.T) {
	t.Parallel()

	got := (lima.Template{
		Images: []lima.TemplateImage{
			{Location: "https://example.com/disk.qcow2", Arch: testHostArch},
			{Location: "https://example.com/rootfs.ext4", Arch: testHostArch},
			{Location: "", Arch: "x86_64"},
		},
	}).ImageLocations()

	want := []string{"https://example.com/disk.qcow2", "https://example.com/rootfs.ext4"}
	runImageLocationsTest(t, got, want)
}

func testTemplateImageLocationsEmpty(t *testing.T) {
	t.Parallel()

	got := (lima.Template{Images: []lima.TemplateImage{}}).ImageLocations()
	runImageLocationsTest(t, got, []string{})
}

func testTemplateImageLocationsNil(t *testing.T) {
	t.Parallel()

	got := (lima.Template{Images: nil}).ImageLocations()
	runImageLocationsTest(t, got, nil)
}

// ── InstanceConfigView.ImageLocations ────────────────────────────────────────

func TestInstanceConfigViewImageLocations(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("multiple images", testInstanceConfigViewImageLocationsMultiple)
	t.Run("empty images", testInstanceConfigViewImageLocationsEmpty)
	t.Run("nil images", testInstanceConfigViewImageLocationsNil)
}

func testInstanceConfigViewImageLocationsMultiple(t *testing.T) {
	t.Parallel()

	got := (lima.InstanceConfigView{
		Images: []lima.Image{
			{Location: "https://example.com/disk1.qcow2", Arch: testHostArch},
			{Location: "https://example.com/disk2.qcow2", Arch: testHostArch},
			{Location: "", Arch: "x86_64"},
		},
	}).ImageLocations()

	want := []string{"https://example.com/disk1.qcow2", "https://example.com/disk2.qcow2"}
	runImageLocationsTest(t, got, want)
}

func testInstanceConfigViewImageLocationsEmpty(t *testing.T) {
	t.Parallel()

	got := (lima.InstanceConfigView{Images: []lima.Image{}}).ImageLocations()
	runImageLocationsTest(t, got, []string{})
}

func testInstanceConfigViewImageLocationsNil(t *testing.T) {
	t.Parallel()

	got := (lima.InstanceConfigView{Images: nil}).ImageLocations()
	runImageLocationsTest(t, got, nil)
}

// ── ResolveTemplate ─────────────────────────────────────────────────────────

func TestResolveTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	yamlOutput := `images:
- location: https://example.com/template-disk.qcow2
  arch: testHostArch
- location: https://example.com/template-rootfs.ext4
  arch: testHostArch`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"template": yamlOutput,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	tmpl, err := client.ResolveTemplate(t.Context(), "ubuntu")
	if err != nil {
		t.Fatalf("ResolveTemplate() error = %v", err)
	}

	if len(tmpl.Images) != 2 {
		t.Fatalf("ResolveTemplate() returned %d images, want 2", len(tmpl.Images))
	}

	if tmpl.Images[0].Location != "https://example.com/template-disk.qcow2" {
		t.Errorf(
			"ResolveTemplate() image[0].Location = %q, want %q",
			tmpl.Images[0].Location,
			"https://example.com/template-disk.qcow2",
		)
	}
}

func TestResolveTemplate_InvalidYAML(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"template": `not valid yaml: [`,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	_, err := client.ResolveTemplate(t.Context(), "ubuntu")
	if err == nil {
		t.Fatal("ResolveTemplate() expected error for invalid YAML, got nil")
	}

	if !strings.Contains(err.Error(), "parse resolved template") {
		t.Errorf("ResolveTemplate() error = %v, want error containing 'parse resolved template'", err)
	}
}

func TestResolveTemplate_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	_, err := client.ResolveTemplate(t.Context(), "ubuntu")
	if err == nil {
		t.Fatal("ResolveTemplate() expected error for failing limactl, got nil")
	}

	if !strings.Contains(err.Error(), "resolve template") {
		t.Errorf("ResolveTemplate() error = %v, want error containing 'resolve template'", err)
	}
}

// ── VerifyTemplate ───────────────────────────────────────────────────────────

// mockTemplateClientWithTemplate returns a configurable template.
type mockTemplateClientWithTemplate struct {
	tmpl lima.Template
}

func (m *mockTemplateClientWithTemplate) ResolveTemplate(_ context.Context, _ string) (lima.Template, error) {
	return m.tmpl, nil
}

func TestVerifyTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("consistent match", testVerifyTemplateConsistentMatch)
	t.Run("mismatch", testVerifyTemplateMismatch)
	t.Run("unknown - no instance images", testVerifyTemplateUnknownNoInstance)
	t.Run("unknown - no template images", testVerifyTemplateUnknownNoTemplate)
}

func testVerifyTemplateConsistentMatch(t *testing.T) {
	t.Parallel()

	instConfig := lima.InstanceConfigView{
		Images: []lima.Image{
			{Location: "https://example.com/shared-image.qcow2", Arch: testHostArch},
			{Location: "https://example.com/unique-image.qcow2", Arch: testHostArch},
		},
	}
	tmpl := lima.Template{
		Images: []lima.TemplateImage{
			{Location: "https://example.com/shared-image.qcow2", Arch: testHostArch},
			{Location: "https://example.com/template-only.qcow2", Arch: testHostArch},
		},
	}
	runVerifyTemplateWithConfig(t, instConfig, tmpl, lima.TemplateConsistent)
}

func testVerifyTemplateMismatch(t *testing.T) {
	t.Parallel()

	instConfig := lima.InstanceConfigView{
		Images: []lima.Image{
			{Location: "https://example.com/instance-only.qcow2", Arch: testHostArch},
		},
	}
	tmpl := lima.Template{
		Images: []lima.TemplateImage{
			{Location: "https://example.com/template-only.qcow2", Arch: testHostArch},
		},
	}
	runVerifyTemplateWithConfig(t, instConfig, tmpl, lima.TemplateMismatch)
}

func testVerifyTemplateUnknownNoInstance(t *testing.T) {
	t.Parallel()

	instConfig := lima.InstanceConfigView{Images: []lima.Image{}}
	tmpl := lima.Template{
		Images: []lima.TemplateImage{
			{Location: "https://example.com/template.qcow2", Arch: testHostArch},
		},
	}
	runVerifyTemplateWithConfig(t, instConfig, tmpl, lima.TemplateUnknown)
}

func testVerifyTemplateUnknownNoTemplate(t *testing.T) {
	t.Parallel()

	instConfig := lima.InstanceConfigView{
		Images: []lima.Image{
			{Location: "https://example.com/instance.qcow2", Arch: testHostArch},
		},
	}
	tmpl := lima.Template{Images: []lima.TemplateImage{}}
	runVerifyTemplateWithConfig(t, instConfig, tmpl, lima.TemplateUnknown)
}

// runVerifyTemplate executes a single VerifyTemplate test case.
func runVerifyTemplate(t *testing.T, configBytes json.RawMessage, tmpl lima.Template, want lima.TemplateMatch) {
	t.Helper()

	inst := newTestInstance(configBytes)
	client := &mockTemplateClientWithTemplate{tmpl: tmpl}

	result, err := lima.VerifyTemplate(t.Context(), client, "ubuntu", inst)
	if err != nil {
		t.Fatalf("VerifyTemplate() error = %v", err)
	}

	if result != want {
		t.Errorf("VerifyTemplate() = %v, want %v", result, want)
	}
}

// runVerifyTemplateWithConfig marshals instConfig and runs a VerifyTemplate test case.
func runVerifyTemplateWithConfig(
	t *testing.T,
	instConfig lima.InstanceConfigView,
	tmpl lima.Template,
	want lima.TemplateMatch,
) {
	t.Helper()

	configBytes, err := json.Marshal(instConfig)
	if err != nil {
		t.Fatalf("failed to marshal config: %v", err)
	}

	runVerifyTemplate(t, configBytes, tmpl, want)
}

func TestVerifyTemplate_InvalidConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	inst := newTestInstance([]byte(`not valid json {`))
	client := &mockTemplateClient{}

	_, err := lima.VerifyTemplate(t.Context(), client, "ubuntu", inst)
	if err == nil {
		t.Fatal("VerifyTemplate() expected error for invalid config JSON, got nil")
	}

	if !strings.Contains(err.Error(), "parse instance config") {
		t.Errorf("VerifyTemplate() error = %v, want error containing 'parse instance config'", err)
	}
}

func TestVerifyTemplate_ResolveError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	inst := newTestInstance(func() json.RawMessage {
		jsonBytes, marshalErr := json.Marshal(lima.InstanceConfigView{
			Images: []lima.Image{{Location: "https://example.com/img.qcow2", Arch: testHostArch}},
		})
		if marshalErr != nil {
			panic(marshalErr)
		}

		return jsonBytes
	}())

	client := &mockTemplateClientError{}

	_, err := lima.VerifyTemplate(t.Context(), client, "ubuntu", inst)
	if err == nil {
		t.Fatal("VerifyTemplate() expected error for template resolve failure, got nil")
	}

	if !strings.Contains(err.Error(), "resolve template") {
		t.Errorf("VerifyTemplate() error = %v, want error containing 'resolve template'", err)
	}
}
func TestListInstance_UnmatchedInstances(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	// Create a custom fake that writes to stderr (not stdout).
	binary := filepath.Join(tmpDir, "limactl")

	err := os.WriteFile(binary, []byte(`#!/bin/sh
echo "unmatched instances" >&2
exit 1
`), 0o755)
	if err != nil {
		t.Fatalf("failed to create fake command: %v", err)
	}

	client := lima.Controller{
		Path: binary,
	}

	_, err = client.ListInstance(context.Background(), "my-inst")
	if err == nil {
		t.Fatal("ListInstance() expected error, got nil")
	}

	if !errors.Is(err, lima.ErrInstanceNotFound) {
		t.Errorf("ListInstance() error = %v, want ErrInstanceNotFound", err)
	}
}

// ── Service CreateInstance/CloneInstance with KeyedLock=nil ────────────────
