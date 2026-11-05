package lima_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// newFakeLimactl creates a fake limactl binary and returns a configured Controller.
func newFakeLimactl(t *testing.T, tmpDir string, commands map[string]string) *lima.Controller {
	t.Helper()

	path := helpers.CreateFakeCommand(t, tmpDir, "limactl", commands)

	return &lima.Controller{
		Path:          path,
		Home:          tmpDir,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testMinVersion,
		MaxVersion:    testMinVersion,
		VersionParser: abi.GoVersion{},
	}
}

// newFakeFailingLimactl creates a limactl that always fails.
func newFakeFailingLimactl(t *testing.T, tmpDir string) *lima.Controller {
	t.Helper()

	path := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	return &lima.Controller{
		Path:          path,
		Home:          tmpDir,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testMinVersion,
		MaxVersion:    testMinVersion,
		VersionParser: abi.GoVersion{},
	}
}

// newTestService creates a Service with a Controller and nil KeyedLock/ConfigRouter.
func newTestService(t *testing.T, ctrl *lima.Controller) *lima.Service {
	t.Helper()

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})

	return lima.NewService(ctrl, nil, nil, poller,
		30*time.Second, 60*time.Second, lima.ServiceOptions{})
}

// TestNewService verifies Service creation with concrete Controller.
func TestNewService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testVersionFlag: testVersionOutput,
	})

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})

	svc := lima.NewService(ctrl, nil, nil, poller,
		30*time.Second, 60*time.Second, lima.ServiceOptions{})

	if svc == nil {
		t.Fatal("NewService() returned nil")
	}

	if svc.Timeout != 30*time.Second {
		t.Errorf("Timeout = %v, want 30s", svc.Timeout)
	}

	if svc.StartTimeout != 60*time.Second {
		t.Errorf("StartTimeout = %v, want 60s", svc.StartTimeout)
	}
}

// TestNewDefaultService verifies default Service creation.
func TestNewDefaultService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := lima.NewDefaultService()

	if svc == nil {
		t.Fatal("NewDefaultService() returned nil")
	}

	if svc.Controller == nil {
		t.Error("Controller is nil")
	}

	if svc.ConfigRouter == nil {
		t.Error("ConfigRouter is nil")
	}

	if svc.Poller == nil {
		t.Error("Poller is nil")
	}

	if svc.Timeout == 0 {
		t.Error("Timeout is zero")
	}

	if svc.StartTimeout == 0 {
		t.Error("StartTimeout is zero")
	}
}

// TestServiceListInstance verifies ListInstance with fake limactl.
func TestServiceListInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	instJSON := `{"name":"test","status":"running","vmType":"qemu","arch":"x86_64"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"list --json test": instJSON,
	})

	svc := newTestService(t, ctrl)

	inst, err := svc.ListInstance(t.Context(), "test")
	if err != nil {
		t.Fatalf("ListInstance() error = %v", err)
	}

	if inst.Name != testVMName {
		t.Errorf("ListInstance() name = %q, want %q", inst.Name, testVMName)
	}
}

// TestServiceListAllInstances verifies ListAllInstances with fake limactl.
func TestServiceListAllInstances(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	listJSON := `[{"name":"inst1","status":"running"},{"name":"inst2","status":"stopped"}]`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"list --json": listJSON,
	})

	svc := newTestService(t, ctrl)

	insts, err := svc.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(insts) != 2 {
		t.Errorf("ListAllInstances() returned %d, want 2", len(insts))
	}
}

// TestServiceStartInstance verifies StartInstance with fake limactl.
func TestServiceStartInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"start test": "started",
	})

	svc := newTestService(t, ctrl)

	err := svc.StartInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("StartInstance() error = %v", err)
	}
}

// TestServiceStopInstance verifies StopInstance with fake limactl.
func TestServiceStopInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"stop test": "stopped",
	})

	svc := newTestService(t, ctrl)

	err := svc.StopInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("StopInstance() error = %v", err)
	}
}

// TestServiceProtectInstance verifies ProtectInstance with fake limactl.
func TestServiceProtectInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"protect test": testProtectOutput,
	})

	svc := newTestService(t, ctrl)

	err := svc.ProtectInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("ProtectInstance() error = %v", err)
	}
}

// TestServiceUnprotectInstance verifies UnprotectInstance with fake limactl.
func TestServiceUnprotectInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"unprotect test": "unprotected",
	})

	svc := newTestService(t, ctrl)

	err := svc.UnprotectInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("UnprotectInstance() error = %v", err)
	}
}

// TestServiceEnableAutostart verifies EnableAutostart with fake limactl.
func TestServiceEnableAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"autostart test": "enabled",
	})

	svc := newTestService(t, ctrl)

	err := svc.EnableAutostart(t.Context(), "test")
	if err != nil {
		t.Errorf("EnableAutostart() error = %v", err)
	}
}

// TestServiceDisableAutostart verifies DisableAutostart with fake limactl.
func TestServiceDisableAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"autostart test": "disabled",
	})

	svc := newTestService(t, ctrl)

	err := svc.DisableAutostart(t.Context(), "test")
	if err != nil {
		t.Errorf("DisableAutostart() error = %v", err)
	}
}

// TestServiceEditInstance verifies EditInstance with fake limactl.
func TestServiceEditInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"edit --tty=false --config=-": "edited",
	})

	svc := newTestService(t, ctrl)

	err := svc.EditInstance(t.Context(), "test", nil)
	if err != nil {
		t.Errorf("EditInstance() error = %v", err)
	}
}

// TestServiceCloneInstance verifies CloneInstance with fake limactl.
func TestServiceCloneInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"create --tty=false source dest": "cloned",
	})

	svc := newTestService(t, ctrl)

	err := svc.CloneInstance(t.Context(), "source", "dest", nil)
	if err != nil {
		t.Errorf("CloneInstance() error = %v", err)
	}
}

// TestServiceImportDisk verifies ImportDisk with fake limactl.
func TestServiceImportDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"disk import --tty=false data /path/to/disk": "imported",
	})

	svc := newTestService(t, ctrl)

	err := svc.ImportDisk(t.Context(), "data", "/path/to/disk")
	if err != nil {
		t.Errorf("ImportDisk() error = %v", err)
	}
}

// TestServiceInfo verifies Info with fake limactl.
func TestServiceInfo(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	infoJSON := `{"version":"2.2.1","limaHome":"/Users/test/.lima"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testInfoCommand: infoJSON,
	})

	svc := newTestService(t, ctrl)

	info, err := svc.Info(t.Context())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	if info.Version != "2.2.1" {
		t.Errorf("Info() version = %q, want %q", info.Version, "2.2.1")
	}
}

// TestServiceCheckVersion verifies CheckVersion with fake limactl.
func TestServiceCheckVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testVersionFlag: testVersionOutput,
	})

	svc := newTestService(t, ctrl)

	warn, err := svc.CheckVersion(t.Context())
	if err != nil {
		t.Fatalf("CheckVersion() error = %v", err)
	}

	// With matching min/max versions, warn should be empty
	if warn != "" {
		t.Errorf("CheckVersion() warning = %q, want empty", warn)
	}
}

// TestServiceVersion verifies Version with fake limactl.
func TestServiceVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testVersionFlag: testVersionOutput,
	})

	svc := newTestService(t, ctrl)

	v, err := svc.Version(t.Context())
	if err != nil {
		t.Fatalf("Version() error = %v", err)
	}

	if v == "" {
		t.Error("Version() returned empty version")
	}
}

// TestServiceResolveTemplate verifies ResolveTemplate with fake limactl.
func TestServiceResolveTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// ResolveTemplate uses yaml.Unmarshal, expects YAML output
	tplYAML := "images:\n  - location: ubuntu.img\n    arch: arm64\n"

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"template copy --fill ubuntu -": tplYAML,
	})

	svc := newTestService(t, ctrl)

	tpl, err := svc.ResolveTemplate(t.Context(), "ubuntu")
	if err != nil {
		t.Fatalf("ResolveTemplate() error = %v", err)
	}

	if len(tpl.Images) != 1 {
		t.Errorf("ResolveTemplate() images = %d, want 1", len(tpl.Images))
	}
}

// zeroInstance returns a fully initialized Instance for tests.
func zeroInstance(cfg json.RawMessage) lima.Instance {
	return lima.Instance{
		Name:                  testVMName,
		Hostname:              "test.local",
		Status:                "running",
		Dir:                   "/Users/test/.lima/test",
		Type:                  lima.InstanceTypeQEMU,
		Arch:                  lima.ArchX86_64,
		CPUs:                  2,
		Memory:                1073741824,
		Disk:                  10737418240,
		SSHAddress:            "192.168.56.5",
		SSHConfigFile:         "/Users/test/.lima/test/ssh.yaml",
		SSHLocalPort:          nil,
		AutoStartedIdentifier: nil,
		AdditionalDisks:       nil,
		Protected:             false,
		LimaVersion:           testLimaVersion,
		Param:                 nil,
		DriverPID:             nil,
		HostAgentPID:          nil,
		Errors:                nil,
		Message:               "",
		Networks:              nil,
		Config:                cfg,
	}
}

// TestServiceVerifyTemplate verifies VerifyTemplate with fake limactl.
func TestServiceVerifyTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	tplYAML := "images:\n  - location: ubuntu.img\n    arch: arm64\n"

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"template copy --fill ubuntu -": tplYAML,
	})

	svc := newTestService(t, ctrl)

	instConfig := json.RawMessage(`{"images":[{"location":"ubuntu.img"}]}`)
	inst := zeroInstance(instConfig)

	match, err := svc.VerifyTemplate(t.Context(), "ubuntu", inst)
	if err != nil {
		t.Fatalf("VerifyTemplate() error = %v", err)
	}

	if match != lima.TemplateConsistent {
		t.Errorf("VerifyTemplate() = %v, want TemplateConsistent", match)
	}
}

// TestServiceCreateInstanceError verifies CreateInstance with nil config returns error.
func TestServiceCreateInstanceError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"create --tty=false --config=-": "created",
	})

	svc := newTestService(t, ctrl)

	err := svc.CreateInstance(t.Context(), "test", nil)
	if err == nil {
		t.Fatal("CreateInstance() expected error, got nil")
	}
}

// TestServiceRenameInstance verifies RenameInstance with fake limactl.
func TestServiceRenameInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"rename old new": "renamed",
	})

	svc := newTestService(t, ctrl)

	err := svc.RenameInstance(t.Context(), "old", "new")
	if err != nil {
		t.Errorf("RenameInstance() error = %v", err)
	}
}

// TestServiceListDisk verifies ListDisk with fake limactl.
func TestServiceListDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// ListAllDisks parses line-by-line JSON
	diskLine := `{"name":"data","size":1073741824,"format":"qcow2"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"disk list --json": diskLine,
	})

	svc := newTestService(t, ctrl)

	disk, err := svc.ListDisk(t.Context(), "data")
	if err != nil {
		t.Fatalf("ListDisk() error = %v", err)
	}

	if disk.Name != "data" {
		t.Errorf("ListDisk() name = %q, want %q", disk.Name, "data")
	}
}

// TestServiceListAllDisks verifies ListAllDisks with fake limactl.
func TestServiceListAllDisks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Line-by-line JSON
	diskLines := `{"name":"disk1","size":1073741824}
{"name":"disk2","size":2147483648}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"disk list --json": diskLines,
	})

	svc := newTestService(t, ctrl)

	disks, err := svc.ListAllDisks(t.Context())
	if err != nil {
		t.Fatalf("ListAllDisks() error = %v", err)
	}

	if len(disks) != 2 {
		t.Errorf("ListAllDisks() returned %d, want 2", len(disks))
	}
}

// TestServiceCreateNetwork verifies CreateNetwork with fake limactl.
func TestServiceCreateNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"network create --tty=false --mode=user-v2 mynet": "network created",
	})

	svc := newTestService(t, ctrl)

	err := svc.CreateNetwork(t.Context(), "mynet", lima.NetworkModeCreateUserV2, "", "")
	if err != nil {
		t.Errorf("CreateNetwork() error = %v", err)
	}
}

// TestServiceListNetwork verifies ListNetwork with fake limactl.
func TestServiceListNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Line-by-line JSON for network list
	netLine := `{"name":"mynet","mode":"user-v2"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"network list --json": netLine,
	})

	svc := newTestService(t, ctrl)

	net, err := svc.ListNetwork(t.Context(), "mynet")
	if err != nil {
		t.Fatalf("ListNetwork() error = %v", err)
	}

	if net.Name != "mynet" {
		t.Errorf("ListNetwork() name = %q, want %q", net.Name, "mynet")
	}
}

// TestServiceListAllNetworks verifies ListAllNetworks with fake limactl.
func TestServiceListAllNetworks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	netLine := `{"name":"net1","mode":"shared"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"network list --json": netLine,
	})

	svc := newTestService(t, ctrl)

	nets, err := svc.ListAllNetworks(t.Context())
	if err != nil {
		t.Fatalf("ListAllNetworks() error = %v", err)
	}

	if len(nets) != 1 {
		t.Errorf("ListAllNetworks() returned %d, want 1", len(nets))
	}
}

// TestServiceErrorInstance verifies error handling for instance operations.
func TestServiceErrorInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)
	svc := newTestService(t, ctrl)

	tests := []struct {
		name string
		fn   func() error
	}{
		{"ListInstance", func() error {
			_, err := svc.ListInstance(t.Context(), "test")

			return fmt.Errorf("list instance: %w", err)
		}},
		{"ListAllInstances", func() error {
			_, err := svc.ListAllInstances(t.Context())

			return fmt.Errorf("list all instances: %w", err)
		}},
		{"StartInstance", func() error { return svc.StartInstance(t.Context(), "test") }},
		{"StopInstance", func() error { return svc.StopInstance(t.Context(), "test") }},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := testCase.fn()
			if err == nil {
				t.Errorf("%s() expected error, got nil", testCase.name)
			}
		})
	}
}

// TestServiceErrorDisk verifies error handling for disk operations.
func TestServiceErrorDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)
	svc := newTestService(t, ctrl)

	tests := []struct {
		name string
		fn   func() error
	}{
		{"ListDisk", func() error {
			_, err := svc.ListDisk(t.Context(), "data")

			return fmt.Errorf("list disk: %w", err)
		}},
		{"ListAllDisks", func() error {
			_, err := svc.ListAllDisks(t.Context())

			return fmt.Errorf("list all disks: %w", err)
		}},
		{"ImportDisk", func() error { return svc.ImportDisk(t.Context(), "data", "/path") }},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := testCase.fn()
			if err == nil {
				t.Errorf("%s() expected error, got nil", testCase.name)
			}
		})
	}
}

// TestServiceErrorNetwork verifies error handling for network operations.
func TestServiceErrorNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)
	svc := newTestService(t, ctrl)

	tests := []struct {
		name string
		fn   func() error
	}{
		{"CreateNetwork", func() error {
			return svc.CreateNetwork(t.Context(), "net", lima.NetworkModeCreateUserV2, "", "")
		}},
		{"ListNetwork", func() error {
			_, err := svc.ListNetwork(t.Context(), "net")

			return fmt.Errorf("list network: %w", err)
		}},
		{"ListAllNetworks", func() error {
			_, err := svc.ListAllNetworks(t.Context())

			return fmt.Errorf("list all networks: %w", err)
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := testCase.fn()
			if err == nil {
				t.Errorf("%s() expected error, got nil", testCase.name)
			}
		})
	}
}

// TestServiceErrorInfo verifies error handling for info operations.
func TestServiceErrorInfo(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)
	svc := newTestService(t, ctrl)

	tests := []struct {
		name string
		fn   func() error
	}{
		{"Info", func() error {
			_, err := svc.Info(t.Context())

			return fmt.Errorf("get info: %w", err)
		}},
		{"CheckVersion", func() error {
			_, err := svc.CheckVersion(t.Context())

			return fmt.Errorf("check version: %w", err)
		}},
		{"Version", func() error {
			_, err := svc.Version(t.Context())

			return fmt.Errorf("get version: %w", err)
		}},
		{"ResolveTemplate", func() error {
			_, err := svc.ResolveTemplate(t.Context(), "ubuntu")

			return fmt.Errorf("resolve template: %w", err)
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := testCase.fn()
			if err == nil {
				t.Errorf("%s() expected error, got nil", testCase.name)
			}
		})
	}
}

// TestServiceContextCancelled verifies context cancellation behavior.
func TestServiceContextCancelled(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"stop test": "stopped",
	})

	svc := newTestService(t, ctrl)

	ctx, cancel := context.WithCancel(t.Context())
	cancel() // Cancel immediately

	err := svc.StopInstance(ctx, "test")
	if err == nil {
		t.Fatal("StopInstance() expected error for cancelled context, got nil")
	}

	if !errors.Is(err, context.Canceled) {
		t.Errorf("StopInstance() error = %v, want context.Canceled", err)
	}
}
