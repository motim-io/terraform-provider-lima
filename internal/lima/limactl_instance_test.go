package lima_test

import (
	"context"
	"encoding/json"
	"errors"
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
		cmdCreate: "instance created",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	resolved := &lima.ResolvedConfig{
		Flags: []string{"--cpus=2", "--memory=4"},
		YAML:  []byte("test config"), Hash: "abc123",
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
		cmdCreate: "instance created",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	resolved := &lima.ResolvedConfig{
		Flags: []string{"--cpus=2"},
		YAML:  []byte("config"), Hash: "abc123",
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
				Binary:   limactl,
				Stdout:   "",
				Args:     []string{"delete", "vm"},
				ExitCode: 1,
				Stderr:   `time="2026-07-27T07:54:14+02:00" level=fatal msg="instance is protected"`,
				Cause:    errTestExit,
			},
			want: true,
		},
		{
			name: testUnrelatedErr,
			err:  errTestSomething,
			want: false,
		},
		{
			name: testNilErr,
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	resolved := &lima.ResolvedConfig{
		Flags: []string{"--cpus=4"},
		YAML:  []byte("edited config"), Hash: "abc123",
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		cmdCreate: "instance cloned",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		cmdCreate: "instance cloned",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	resolved := &lima.ResolvedConfig{
		Flags: []string{"--cpus=8"},
		YAML:  []byte("cloned config"), Hash: "abc123",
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
	instanceJSON := `{"name":"test-instance","status":"running","dir":"/Users/test/.lima/test-instance","vmType":"qemu","arch":"aarch64","cpus":4,"memory":8589934592,"disk":107374182400,"sshAddress":"192.168.56.1","sshConfigFile":"","sshLocalPort":5522,"protected":false,"limaVersion":"2.2.1"}`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"list --json": instanceJSON,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		"list --json": "",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		"list --json": `not valid json {`,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
	instancesJSON := `[{"name":"vm1","status":"running","dir":"/Users/test/.lima/vm1","vmType":"qemu","arch":"aarch64","cpus":2,"memory":4294967296,"disk":53687091200,"sshAddress":"192.168.56.2","sshConfigFile":"","protected":false,"limaVersion":"2.2.1"},
{"name":"vm2","status":"stopped","dir":"/Users/test/.lima/vm2","vmType":"vz","arch":"aarch64","cpus":4,"memory":8589934592,"disk":107374182400,"sshAddress":"192.168.56.3","sshConfigFile":"","protected":true,"limaVersion":"2.2.1"}]`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"list --json": instancesJSON,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		"list --json": "",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		"list --json": `not valid json {`,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	_, err := client.ListAllInstances(t.Context())
	if err == nil {
		t.Fatal("ListAllInstances() expected error for invalid JSON, got nil")
	}

	if !strings.Contains(err.Error(), "parse Limactl list output") {
		t.Errorf("ListAllInstances() error = %v, want error containing 'parse Limactl list output'", err)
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	_, err := client.ListAllInstances(t.Context())
	if err == nil {
		t.Fatal("ListAllInstances() expected error for failing limactl, got nil")
	}
}

// ── Template.ImageLocations ─────────────────────────────────────────────────

func TestTemplateImageLocations(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name     string
		template lima.Template
		want     []string
	}{
		{
			name: "multiple images",
			template: lima.Template{
				Images: []lima.TemplateImage{
					{Location: "https://example.com/disk.qcow2", Arch: "aarch64"},
					{Location: "https://example.com/rootfs.ext4", Arch: "aarch64"},
					{Location: "", Arch: "x86_64"},
				},
			},
			want: []string{"https://example.com/disk.qcow2", "https://example.com/rootfs.ext4"},
		},
		{
			name:     "empty images",
			template: lima.Template{Images: []lima.TemplateImage{}},
			want:     []string{},
		},
		{
			name:     "nil images",
			template: lima.Template{},
			want:     nil,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := testCase.template.ImageLocations()
			if len(got) != len(testCase.want) {
				t.Errorf("ImageLocations() returned %d locations, want %d", len(got), len(testCase.want))

				return
			}

			for i := range got {
				if got[i] != testCase.want[i] {
					t.Errorf("ImageLocations()[%d] = %q, want %q", i, got[i], testCase.want[i])
				}
			}
		})
	}
}

// ── InstanceConfigView.ImageLocations ────────────────────────────────────────

func TestInstanceConfigViewImageLocations(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name       string
		configView lima.InstanceConfigView
		want       []string
	}{
		{
			name: "multiple images",
			configView: lima.InstanceConfigView{
				Images: []lima.Image{
					{Location: "https://example.com/disk1.qcow2", Arch: "aarch64"},
					{Location: "https://example.com/disk2.qcow2", Arch: "aarch64"},
					{Location: "", Arch: "x86_64"},
				},
			},
			want: []string{"https://example.com/disk1.qcow2", "https://example.com/disk2.qcow2"},
		},
		{
			name:       "empty images",
			configView: lima.InstanceConfigView{Images: []lima.Image{}},
			want:       []string{},
		},
		{
			name:       "nil images",
			configView: lima.InstanceConfigView{},
			want:       nil,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := testCase.configView.ImageLocations()
			if len(got) != len(testCase.want) {
				t.Errorf("ImageLocations() returned %d locations, want %d", len(got), len(testCase.want))

				return
			}

			for i := range got {
				if got[i] != testCase.want[i] {
					t.Errorf("ImageLocations()[%d] = %q, want %q", i, got[i], testCase.want[i])
				}
			}
		})
	}
}

// ── ResolveTemplate ─────────────────────────────────────────────────────────

func TestResolveTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	yamlOutput := `images:
- location: https://example.com/template-disk.qcow2
  arch: aarch64
- location: https://example.com/template-rootfs.ext4
  arch: aarch64`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"template": yamlOutput,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	tmpl, err := client.ResolveTemplate(t.Context(), "ubuntu")
	if err != nil {
		t.Fatalf("ResolveTemplate() error = %v", err)
	}

	if len(tmpl.Images) != 2 {
		t.Fatalf("ResolveTemplate() returned %d images, want 2", len(tmpl.Images))
	}

	if tmpl.Images[0].Location != "https://example.com/template-disk.qcow2" {
		t.Errorf("ResolveTemplate() image[0].Location = %q, want %q", tmpl.Images[0].Location, "https://example.com/template-disk.qcow2")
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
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

	tests := []struct {
		name       string
		instConfig lima.InstanceConfigView
		tmpl       lima.Template
		want       lima.TemplateMatch
	}{
		{
			name: "consistent match",
			instConfig: lima.InstanceConfigView{
				Images: []lima.Image{
					{Location: "https://example.com/shared-image.qcow2", Arch: "aarch64"},
					{Location: "https://example.com/unique-image.qcow2", Arch: "aarch64"},
				},
			},
			tmpl: lima.Template{
				Images: []lima.TemplateImage{
					{Location: "https://example.com/shared-image.qcow2", Arch: "aarch64"},
					{Location: "https://example.com/template-only.qcow2", Arch: "aarch64"},
				},
			},
			want: lima.TemplateConsistent,
		},
		{
			name: "mismatch",
			instConfig: lima.InstanceConfigView{
				Images: []lima.Image{
					{Location: "https://example.com/instance-only.qcow2", Arch: "aarch64"},
				},
			},
			tmpl: lima.Template{
				Images: []lima.TemplateImage{
					{Location: "https://example.com/template-only.qcow2", Arch: "aarch64"},
				},
			},
			want: lima.TemplateMismatch,
		},
		{
			name: "unknown - no instance images",
			instConfig: lima.InstanceConfigView{
				Images: []lima.Image{},
			},
			tmpl: lima.Template{
				Images: []lima.TemplateImage{
					{Location: "https://example.com/template.qcow2", Arch: "aarch64"},
				},
			},
			want: lima.TemplateUnknown,
		},
		{
			name: "unknown - no template images",
			instConfig: lima.InstanceConfigView{
				Images: []lima.Image{
					{Location: "https://example.com/instance.qcow2", Arch: "aarch64"},
				},
			},
			tmpl: lima.Template{Images: []lima.TemplateImage{}},
			want: lima.TemplateUnknown,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			configBytes, err := json.Marshal(testCase.instConfig)
			if err != nil {
				t.Fatalf("failed to marshal config: %v", err)
			}

			inst := lima.Instance{Config: configBytes}
			client := &mockTemplateClientWithTemplate{tmpl: testCase.tmpl}

			result, err := lima.VerifyTemplate(t.Context(), client, "ubuntu", inst)
			if err != nil {
				t.Fatalf("VerifyTemplate() error = %v", err)
			}

			if result != testCase.want {
				t.Errorf("VerifyTemplate() = %v, want %v", result, testCase.want)
			}
		})
	}
}

func TestVerifyTemplate_InvalidConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	inst := lima.Instance{Config: []byte(`not valid json {`)}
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

	inst := lima.Instance{
		Config: func() json.RawMessage {
			b, marshalErr := json.Marshal(lima.InstanceConfigView{
				Images: []lima.Image{{Location: "https://example.com/img.qcow2", Arch: "aarch64"}},
			})
			if marshalErr != nil {
				panic(marshalErr)
			}

			return b
		}(),
	}

	client := &mockTemplateClientError{}

	_, err := lima.VerifyTemplate(t.Context(), client, "ubuntu", inst)
	if err == nil {
		t.Fatal("VerifyTemplate() expected error for template resolve failure, got nil")
	}

	if !strings.Contains(err.Error(), "resolve template") {
		t.Errorf("VerifyTemplate() error = %v, want error containing 'resolve template'", err)
	}
}
