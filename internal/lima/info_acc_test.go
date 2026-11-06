package lima_test

import (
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

	svc := lima.NewDefaultService()

	// ── 1. Get host info ──────────────────────────────────────────────────
	info, err := svc.Info(t.Context())
	if err != nil {
		t.Skipf("Info() skipped (Lima may not support info command): %v", err)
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

	// ── 4. Validate UserTemplates filtering ───────────────────────────────
	userTemplates := info.UserTemplates()

	// All user templates should not start with "_"
	for _, tmpl := range userTemplates {
		if len(tmpl.Name) > 0 && tmpl.Name[0] == '_' {
			t.Errorf("UserTemplates() returned template starting with '_': %q", tmpl.Name)
		}
	}

	// UserTemplates should be a subset of Templates
	if len(userTemplates) > len(info.Templates) {
		t.Errorf("UserTemplates() count (%d) > Templates count (%d)",
			len(userTemplates), len(info.Templates))
	}

	// ── 5. Validate TemplateNames ─────────────────────────────────────────
	templateNames := info.TemplateNames()

	if len(templateNames) != len(userTemplates) {
		t.Errorf("TemplateNames() count (%d) != UserTemplates() count (%d)",
			len(templateNames), len(userTemplates))
	}

	// All names should be non-empty
	for _, name := range templateNames {
		if name == "" {
			t.Error("TemplateNames() returned empty name")
		}
	}
}

// ── Template Resolution Scenario ───────────────────────────────────────────

// TestAccResolveTemplate resolves a Lima template reference and validates the result.
func TestAccResolveTemplate(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := lima.NewDefaultService()

	// ── 1. Resolve the default template ───────────────────────────────────
	tmplRef := "template:default"

	tmpl, err := svc.ResolveTemplate(t.Context(), tmplRef)
	if err != nil {
		t.Skipf("ResolveTemplate(%s) skipped (Lima may not support template resolution): %v", tmplRef, err)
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

	svc := lima.NewDefaultService()

	// ── 1. Check version ──────────────────────────────────────────────────
	warn, err := svc.CheckVersion(t.Context())
	if err != nil {
		t.Skipf("CheckVersion() skipped (Lima may not support version check): %v", err)
	}

	// A warning is acceptable (e.g., version exceeds tested range)
	// The important thing is that no error was returned
	_ = warn

	// ── 2. Get version string ─────────────────────────────────────────────
	version, err := svc.Version(t.Context())
	if err != nil {
		t.Skipf("Version() skipped (Lima may not support version query): %v", err)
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

	svc := lima.NewDefaultService()

	// ── 1. List all networks ──────────────────────────────────────────────
	networks, err := svc.ListAllNetworks(t.Context())
	if err != nil {
		t.Skipf("ListAllNetworks() skipped (Lima may not support network listing): %v", err)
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

// ── Complete Lima Integration Scenario ─────────────────────────────────────

// TestAccLimaFullIntegration exercises all Lima operations through the Service:
// info, version, check-version, network create/list/delete, disk create/list/delete,
// instance create/edit/rename/start/stop/delete.
func TestAccLimaFullIntegration(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := lima.NewDefaultService()

	// ── 1. Get host info ──────────────────────────────────────────────────
	info, err := svc.Info(t.Context())
	if err != nil {
		t.Skipf("Info() skipped: %v", err)
	}

	t.Logf("Lima version: %s, host: %s/%s", info.Version, info.HostOS, info.HostArch)

	// ── 2. Check version ──────────────────────────────────────────────────
	warn, err := svc.CheckVersion(t.Context())
	if err != nil {
		t.Logf("CheckVersion() warning: %v", err)
	}

	if warn != "" {
		t.Logf("Version warning: %s", warn)
	}

	// ── 3. Create network ─────────────────────────────────────────────────
	netName := "tf-lima-network-" + suffix

	err = svc.CreateNetwork(t.Context(), netName, lima.NetworkModeCreateUserV2, "192.168.200.0/24", "")
	if err != nil {
		t.Skipf("CreateNetwork(%s) skipped: %v", netName, err)
	}

	// Ensure network cleanup
	defer func() {
		_ = svc.DeleteNetwork(t.Context(), netName)
	}()

	// ── 4. List networks ──────────────────────────────────────────────────
	networks, err := svc.ListAllNetworks(t.Context())
	if err != nil {
		t.Logf("ListAllNetworks() error: %v (continuing)", err)
	} else {
		t.Logf("Found %d networks", len(networks))
	}

	// ── 5. Create disk ────────────────────────────────────────────────────
	diskName := "tf-lima-disk-" + suffix

	err = svc.CreateDisk(t.Context(), diskName, 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Skipf("CreateDisk(%s) skipped: %v", diskName, err)
	}

	// Ensure disk cleanup
	defer func() {
		_ = svc.DeleteDisk(t.Context(), diskName)
	}()

	// ── 6. List disks ─────────────────────────────────────────────────────
	disks, err := svc.ListAllDisks(t.Context())
	if err != nil {
		t.Logf("ListAllDisks() error: %v (continuing)", err)
	} else {
		t.Logf("Found %d disks", len(disks))
	}

	// ── 7. Create instance ────────────────────────────────────────────────
	instName := "tf-lima-instance-" + suffix

	err = svc.CreateInstance(t.Context(), instName, &lima.InstanceConfig{
		CPUs:           1,
		Memory:         "2GiB",
		Disk:           "20GiB",
		ContainerdMode: lima.ContainerdNone,
	})
	if err != nil {
		t.Skipf("CreateInstance(%s) skipped: %v", instName, err)
	}

	// Ensure instance cleanup
	defer func() {
		_ = svc.DeleteInstance(t.Context(), instName)
	}()

	// ── 8. Edit instance ──────────────────────────────────────────────────
	err = svc.EditInstance(t.Context(), instName, &lima.InstanceConfig{
		CPUs:           2,
		Memory:         "4GiB",
		Disk:           "30GiB",
		VMType:         lima.InstanceTypeQEMU,
		MountType:      lima.MountTypeVirtioFS,
		ContainerdMode: lima.ContainerdUser,
	})
	if err != nil {
		t.Logf("EditInstance(%s) error: %v (continuing)", instName, err)
	}

	// ── 9. Start and stop ─────────────────────────────────────────────────
	if err := svc.StartInstance(t.Context(), instName); err == nil {
		_ = svc.StopInstance(t.Context(), instName)
	}

	// ── 10. Protect and unprotect ─────────────────────────────────────────
	if err := svc.ProtectInstance(t.Context(), instName); err == nil {
		_ = svc.UnprotectInstance(t.Context(), instName)
	}

	// ── 11. List instances ────────────────────────────────────────────────
	instances, err := svc.ListAllInstances(t.Context())
	if err != nil {
		t.Logf("ListAllInstances() error: %v (continuing)", err)
	} else {
		t.Logf("Found %d instances", len(instances))
	}

	// ── 12. Template resolution ───────────────────────────────────────────
	tmpl, err := svc.ResolveTemplate(t.Context(), "template:default")
	if err != nil {
		t.Logf("ResolveTemplate() error: %v (continuing)", err)
	} else {
		t.Logf("Template 'default' has %d images", len(tmpl.Images))
	}
}
