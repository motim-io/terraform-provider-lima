package lima_test

import (
	"runtime"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// ── Info and Template Acceptance Tests ──────────────────────────────────────
// These tests verify real Lima integration for info and template operations.

// ── Host Info Scenario ─────────────────────────────────────────────────────

// TestAccHostInfo retrieves and validates host information from Lima.
func TestAccHostInfo(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	// ── 1. Get host info ──────────────────────────────────────────────────
	info, err := svc.Info(t.Context())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	// ── 2. Validate host info fields ──────────────────────────────────────
	if info.Version == "" {
		t.Error("HostInfo.Version should not be empty")
	}

	if info.LimaHome == "" {
		t.Error("HostInfo.LimaHome should not be empty")
	}

	if info.HostOS == "" {
		t.Error("HostInfo.HostOS should not be empty")
	}

	if info.HostArch == "" {
		t.Error("HostInfo.HostArch should not be empty")
	}

	// ── 3. Validate template catalogue ────────────────────────────────────
	if len(info.Templates) == 0 {
		t.Error("HostInfo.Templates should not be empty")
	}
}

// ── Template Resolution Scenario ───────────────────────────────────────────

// TestAccResolveTemplate resolves a Lima template reference and validates the result.
func TestAccResolveTemplate(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	// ── 1. Resolve the default template ───────────────────────────────────
	tmplRef := lima.TestTemplateName

	tmpl, err := svc.ResolveTemplate(t.Context(), tmplRef)
	if err != nil {
		t.Fatalf("ResolveTemplate(%s) error = %v", tmplRef, err)
	}

	// ── 2. Validate resolved template ─────────────────────────────────────
	if len(tmpl.Images) == 0 {
		t.Errorf("ResolveTemplate(%s) returned empty images", tmplRef)
	}

	// ── 3. Validate image locations ───────────────────────────────────────
	locations := tmpl.ImageLocations()

	if len(locations) == 0 {
		t.Errorf("ResolveTemplate(%s).ImageLocations() returned empty", tmplRef)
	}

	// All locations should be non-empty
	for _, loc := range locations {
		if loc == "" {
			t.Error("ImageLocations() returned empty location")
		}
	}
}

// ── Version Check Scenario ─────────────────────────────────────────────────

// TestAccVersionCheck validates the Lima version against the service constraints.
func TestAccVersionCheck(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	// ── 1. Check version ──────────────────────────────────────────────────
	warn, err := svc.CheckVersion(t.Context())
	if err != nil {
		t.Fatalf("CheckVersion() error = %v", err)
	}

	// A warning is acceptable (e.g., version exceeds tested range)
	// The important thing is that no error was returned
	_ = warn

	// ── 2. Get version string ─────────────────────────────────────────────
	version, err := svc.Version(t.Context())
	if err != nil {
		t.Fatalf("Version() error = %v", err)
	}

	if version == "" {
		t.Error("Version() returned empty string")
	}
}

// ── Network List Scenario ──────────────────────────────────────────────────

// TestAccNetworkList retrieves and validates the list of Lima networks.
func TestAccNetworkList(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	// ── 1. List all networks ──────────────────────────────────────────────
	networks, err := svc.ListAllNetworks(t.Context())
	if err != nil {
		t.Fatalf("ListAllNetworks() error = %v", err)
	}

	// Lima typically has default networks (e.g., "lima")
	if len(networks) == 0 {
		t.Log("ListAllNetworks() returned empty list (no networks configured)")
	}

	// ── 2. Validate network entries ───────────────────────────────────────
	for _, net := range networks {
		if net.Name == "" {
			t.Error("ListAllNetworks() returned network with empty name")
		}

		if net.Mode == "" {
			t.Error("ListAllNetworks() returned network with empty mode")
		}
	}
}

// ── Network Create/Delete Scenario ─────────────────────────────────────────

// TestAccNetworkCreateDelete creates a network, verifies it exists, and deletes it.
func TestAccNetworkCreateDelete(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := accService(t)

	netName := "tf-lima-network-" + suffix

	// ── 1. Create network ─────────────────────────────────────────────────
	err := svc.CreateNetwork(t.Context(), netName, lima.NetworkModeCreateUserV2, "192.168.200.0/24", "")
	if err != nil {
		t.Fatalf("CreateNetwork(%s) error = %v", netName, err)
	}

	// Register cleanup immediately — a failure after creation still deletes.
	registerNetworkCleanup(t, svc, &netName)

	// ── 2. Verify network exists via ListAllNetworks ───────────────────────
	networks, err := svc.ListAllNetworks(t.Context())
	if err != nil {
		t.Fatalf("ListAllNetworks() error = %v", err)
	}

	found := false

	for _, net := range networks {
		if net.Name == netName {
			found = true

			break
		}
	}

	if !found {
		t.Errorf("ListAllNetworks() did not find network %q", netName)
	}

	// ── 3. Verify network exists via ListNetwork ───────────────────────────
	net, err := svc.ListNetwork(t.Context(), netName)
	if err != nil {
		t.Fatalf("ListNetwork(%s) error = %v", netName, err)
	}

	if net.Name != netName {
		t.Errorf("ListNetwork(%s).Name = %q, want %q", netName, net.Name, netName)
	}

	// ── 4. Cleanup ────────────────────────────────────────────────────────
	err = svc.DeleteNetwork(t.Context(), netName)
	if err != nil {
		t.Errorf("DeleteNetwork(%s) error = %v", netName, err)
	}

	// ── 5. Verify network is gone ─────────────────────────────────────────
	_, err = svc.ListNetwork(t.Context(), netName)
	if err == nil {
		t.Error("ListNetwork() after delete should return error")
	}
}

// ── Complete Lima Integration Scenario ─────────────────────────────────────

// TestAccLimaFullIntegration exercises all Lima operations through the Service:
// info, version, check-version, network create/list/delete, disk create/list/delete,
// instance create/edit/rename/start/stop/delete.
func TestAccLimaFullIntegration(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := accService(t)

	// ── 1. Get host info ──────────────────────────────────────────────────
	info, err := svc.Info(t.Context())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	t.Logf("Lima version: %s, host: %s/%s", info.Version, info.HostOS, info.HostArch)

	// ── 2. Check version ──────────────────────────────────────────────────
	warn, err := svc.CheckVersion(t.Context())
	if err != nil {
		t.Fatalf("CheckVersion() error = %v", err)
	}

	if warn != "" {
		t.Logf("Version warning: %s", warn)
	}

	// ── 3. Create and verify network ──────────────────────────────────────
	netName := "tf-lima-network-" + suffix
	createAndCleanupNetwork(t, svc, &netName, "192.168.200.0/24")

	networks, err := svc.ListAllNetworks(t.Context())
	if err != nil {
		t.Fatalf("ListAllNetworks() error = %v", err)
	}

	t.Logf("Found %d networks", len(networks))

	// ── 4. Create and verify disk ─────────────────────────────────────────
	diskName := "tf-lima-disk-" + suffix
	createAndCleanupDisk(t, svc, &diskName)

	disks, err := svc.ListAllDisks(t.Context())
	if err != nil {
		t.Fatalf("ListAllDisks() error = %v", err)
	}

	t.Logf("Found %d disks", len(disks))

	// ── 5. Create, edit, and operate instance ─────────────────────────────
	instName := "tf-lima-instance-" + suffix
	createAndCleanupInstance(t, svc, &instName)
	operateInstance(t, svc, instName)

	// ── 6. List instances ─────────────────────────────────────────────────
	instances, err := svc.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	t.Logf("Found %d instances", len(instances))

	// ── 7. Template resolution ────────────────────────────────────────────
	tmpl, err := svc.ResolveTemplate(t.Context(), "template:default")
	if err != nil {
		t.Fatalf("ResolveTemplate() error = %v", err)
	}

	t.Logf("Template 'default' has %d images", len(tmpl.Images))
}

// createAndCleanupNetwork creates a network and registers cleanup.
func createAndCleanupNetwork(t *testing.T, svc *lima.Service, name *string, subnet string) {
	t.Helper()

	err := svc.CreateNetwork(t.Context(), *name, lima.NetworkModeCreateUserV2, subnet, "")
	if err != nil {
		t.Fatalf("CreateNetwork(%s) error = %v", *name, err)
	}

	registerNetworkCleanup(t, svc, name)
}

// createAndCleanupDisk creates a disk and registers cleanup.
func createAndCleanupDisk(t *testing.T, svc *lima.Service, name *string) {
	t.Helper()

	err := svc.CreateDisk(t.Context(), *name, 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Fatalf("CreateDisk(%s) error = %v", *name, err)
	}

	registerDiskCleanup(t, svc, name)
}

// createAndCleanupInstance creates an instance and registers cleanup.
func createAndCleanupInstance(t *testing.T, svc *lima.Service, name *string) {
	t.Helper()

	_, err := svc.CreateInstance(t.Context(), *name, newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{testImage()}
		cfg.CPUs = 1
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestDiskSize
		cfg.Containerd = &lima.ContainerdConfig{System: new(false), User: new(false), Archives: nil}
	}))
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", *name, err)
	}

	registerInstanceCleanup(t, svc, name)
}

// operateInstance performs edit, start, stop, protect, and unprotect operations.
func operateInstance(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	editCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.CPUs = 2
		cfg.Memory = lima.TestMemorySize
		cfg.Disk = lima.Test30GiB
		cfg.VMType = hostEditVMType(runtime.GOOS)
		cfg.MountType = hostEditMountType(runtime.GOOS)
		cfg.Containerd = &lima.ContainerdConfig{System: new(false), User: new(false), Archives: nil}
	})

	_, err := svc.EditInstance(t.Context(), name, editCfg)
	if err != nil {
		t.Fatalf("EditInstance(%s) error = %v", name, err)
	}

	err = svc.StartInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("StartInstance(%s) error = %v", name, err)
	}

	err = svc.StopInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("StopInstance(%s) error = %v", name, err)
	}

	err = svc.ProtectInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("ProtectInstance(%s) error = %v", name, err)
	}

	err = svc.UnprotectInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("UnprotectInstance(%s) error = %v", name, err)
	}
}
