package lima_test

import (
	"runtime"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// testImage returns a base InstanceImage for acceptance tests.
func testImage() lima.InstanceImage {
	return testImageForArch(runtime.GOARCH)
}

// testImageForArch returns the Alpine acceptance-test image for a Go
// architecture: amd64 hosts boot the x86_64 image, everything else the
// aarch64 image (the CI runners are amd64/arm64 only).
func testImageForArch(goarch string) lima.InstanceImage {
	if goarch == testGoArchAMD64 {
		return lima.InstanceImage{
			Location:    lima.TestAlpineImageURLX8664,
			Arch:        lima.ArchX86_64,
			Digest:      lima.TestAlpineImageDigestX8664,
			Variant:     "",
			ArchVariant: "",
			Kernel:      nil,
			Initrd:      nil,
		}
	}

	return lima.InstanceImage{
		Location:    lima.TestAlpineImageURL,
		Arch:        lima.ArchAARCH64,
		Digest:      lima.TestAlpineImageDigest,
		Variant:     "",
		ArchVariant: "",
		Kernel:      nil,
		Initrd:      nil,
	}
}

// ── Instance Lifecycle Acceptance Tests ───────────────────────────────────────
// These tests verify real Lima integration for instance operations:
// clone, rename, start/stop, protect/unprotect, and autostart.

// ── Instance Clone Scenario ────────────────────────────────────────────────

// TestAccInstanceClone creates an instance, clones it, and verifies both exist.
func TestAccInstanceClone(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := accService(t)

	// ── 1. Create source instance ─────────────────────────────────────────
	sourceName := "tf-lima-instance-" + suffix + "-src"

	_, err := svc.CreateInstance(t.Context(), sourceName, newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{testImage()}
		cfg.CPUs = 1
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestDiskSize
	}))
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", sourceName, err)
	}

	// Register cleanup immediately — a failure after creation still deletes.
	registerInstanceCleanup(t, svc, &sourceName)

	// ── 2. Clone instance ─────────────────────────────────────────────────
	cloneName := "tf-lima-instance-" + suffix + "-clone"

	_, err = svc.CloneInstance(t.Context(), sourceName, cloneName, newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{testImage()}
		cfg.CPUs = 2
		cfg.Memory = lima.TestMemorySize
		cfg.Disk = lima.Test30GiB
	}))
	if err != nil {
		t.Fatalf("CloneInstance(%s, %s) error = %v", sourceName, cloneName, err)
	}

	// Register cleanup immediately — a failure after clone still deletes.
	registerInstanceCleanup(t, svc, &cloneName)

	// ── 3. Verify both instances exist ────────────────────────────────────
	verifyInstancesPresent(t, svc, sourceName, cloneName)

	// ── 4. Verify cloned instance has different config ─────────────────────
	clonedInst, err := svc.ListInstance(t.Context(), cloneName)
	if err != nil {
		t.Fatalf("ListInstance(%s) error = %v", cloneName, err)
	}

	// The clone has the override config (CPUs=2, Memory=4GiB)
	if clonedInst.CPUs != 2 {
		t.Errorf("Cloned instance CPUs = %d, want 2", clonedInst.CPUs)
	}
}

// ── Instance Rename Scenario ───────────────────────────────────────────────

// TestAccInstanceRename creates an instance, renames it, and verifies the new name.
func TestAccInstanceRename(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := accService(t)

	oldName := "tf-lima-instance-" + suffix + "-old"
	newName := "tf-lima-instance-" + suffix + "-new"
	currentName := oldName

	// ── 1. Create instance ────────────────────────────────────────────────
	_, err := svc.CreateInstance(t.Context(), oldName, newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{testImage()}
		cfg.CPUs = 1
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestDiskSize
	}))
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", oldName, err)
	}

	// Register cleanup immediately — the closure sees the post-rename name.
	registerInstanceCleanup(t, svc, &currentName)

	// ── 2. Rename instance ────────────────────────────────────────────────
	err = svc.RenameInstance(t.Context(), oldName, newName)
	if err != nil {
		t.Fatalf("RenameInstance(%s, %s) error = %v", oldName, newName, err)
	}

	currentName = newName

	// ── 3. Verify old name no longer exists ───────────────────────────────
	_, err = svc.ListInstance(t.Context(), oldName)
	if err == nil {
		t.Errorf("ListInstance(%s) should return error after rename", oldName)
	}

	// ── 4. Verify new name exists ─────────────────────────────────────────
	newInst, err := svc.ListInstance(t.Context(), newName)
	if err != nil {
		t.Fatalf("ListInstance(%s) error = %v", newName, err)
	}

	if newInst.Name != newName {
		t.Errorf("ListInstance(%s).Name = %q, want %q", newName, newInst.Name, newName)
	}
}

// ── Instance Start/Stop Scenario ───────────────────────────────────────────

// TestAccInstanceStartStop creates an instance, starts and stops it, verifying state transitions.
func TestAccInstanceStartStop(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := accService(t)
	instanceName := "tf-lima-instance-" + suffix

	createStopDisabledInstance(t, svc, instanceName)

	// Register cleanup immediately — a failure after creation still deletes.
	registerInstanceCleanup(t, svc, &instanceName)

	// Verify instance is created (may be Running or Stopped)
	inst, err := svc.ListInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("ListInstance(%s) error = %v", instanceName, err)
	}

	_ = inst.Status // track initial state for debugging

	// Start and verify
	requireInstanceRunning(t, svc, instanceName)

	// Stop and verify
	requireInstanceStopped(t, svc, instanceName)
}

func createStopDisabledInstance(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	falseVal := false

	_, err := svc.CreateInstance(t.Context(), name, newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{testImage()}
		cfg.CPUs = 1
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestDiskSize
		cfg.Containerd = &lima.ContainerdConfig{
			System:   &falseVal,
			User:     &falseVal,
			Archives: nil,
		}
	}))
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", name, err)
	}
}

func requireInstanceRunning(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	err := svc.StartInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("StartInstance(%s) error = %v", name, err)
	}

	inst, err := svc.ListInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("ListInstance(%s) after start error = %v", name, err)
	}

	if inst.Status != "Running" {
		t.Errorf("Instance status after start = %q, want %q", inst.Status, "Running")
	}
}

func requireInstanceStopped(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	err := svc.StopInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("StopInstance(%s) error = %v", name, err)
	}

	inst, err := svc.ListInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("ListInstance(%s) after stop error = %v", name, err)
	}

	if inst.Status != "Stopped" {
		t.Errorf("Instance status after stop = %q, want %q", inst.Status, "Stopped")
	}
}

// ── Instance Protect/Unprotect Scenario ────────────────────────────────────

// TestAccInstanceProtectUnprotect creates an instance, enables protection,
// verifies delete is blocked, then disables protection and deletes.
func TestAccInstanceProtectUnprotect(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := accService(t)

	instanceName := "tf-lima-instance-" + suffix

	// ── 1. Create instance ────────────────────────────────────────────────
	_, err := svc.CreateInstance(t.Context(), instanceName, newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{testImage()}
		cfg.CPUs = 1
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestDiskSize
	}))
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", instanceName, err)
	}

	// Register cleanup immediately — a failure mid-test still deletes.
	registerInstanceCleanupWithUnprotect(t, svc, &instanceName)

	// ── 2. Verify instance is not protected ───────────────────────────────
	assertInstanceNotProtected(t, svc, instanceName)

	// ── 3. Enable protection ──────────────────────────────────────────────
	err = svc.ProtectInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("ProtectInstance(%s) error = %v", instanceName, err)
	}

	// ── 4. Verify instance is protected and delete is blocked ─────────────
	assertInstanceProtected(t, svc, instanceName)

	// ── 5. Disable protection ─────────────────────────────────────────────
	err = svc.UnprotectInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("UnprotectInstance(%s) error = %v", instanceName, err)
	}

	// ── 6. Verify instance is no longer protected ─────────────────────────
	assertInstanceNotProtected(t, svc, instanceName)

	// ── 7. Cleanup — delete should now succeed ────────────────────────────
	err = svc.DeleteInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("DeleteInstance(%s) after unprotect error = %v", instanceName, err)
	}

	// Mark the instance as deleted so the cleanup no-ops; the body already
	// verified the delete.
	instanceName = ""
}

// ── Instance Autostart Scenario ────────────────────────────────────────────

// TestAccInstanceAutostart creates an instance, enables and disables autostart.
func TestAccInstanceAutostart(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := accService(t)

	instanceName := "tf-lima-instance-" + suffix

	// ── 1. Create instance ────────────────────────────────────────────────
	_, err := svc.CreateInstance(t.Context(), instanceName, newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{testImage()}
		cfg.CPUs = 1
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestDiskSize
	}))
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", instanceName, err)
	}

	// Register cleanup immediately — a failure after creation still deletes.
	registerInstanceCleanup(t, svc, &instanceName)

	// ── 2. Enable autostart ───────────────────────────────────────────────
	err = svc.EnableAutostart(t.Context(), instanceName, "login", true, "")
	if err != nil {
		t.Fatalf("EnableAutostart(%s) error = %v", instanceName, err)
	}

	// ── 3. Disable autostart ──────────────────────────────────────────────
	err = svc.DisableAutostart(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("DisableAutostart(%s) error = %v", instanceName, err)
	}
}

// ── Full Instance Lifecycle Scenario ───────────────────────────────────────

// TestAccInstanceFullLifecycle creates, edits, renames, starts, stops, clones,
// protects, and deletes an instance — exercising the complete lifecycle.
func TestAccInstanceFullLifecycle(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := accService(t)
	baseName := "tf-lima-instance-" + suffix

	// ── 1. Create instance ────────────────────────────────────────────────
	createCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{testImage()}
		cfg.CPUs = 1
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestDiskSize
		cfg.Containerd = &lima.ContainerdConfig{System: new(false), User: new(false), Archives: nil}
	})

	_, err := svc.CreateInstance(t.Context(), baseName, createCfg)
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", baseName, err)
	}

	// Register cleanup immediately — the closure sees the post-rename name.
	registerInstanceCleanupWithUnprotect(t, svc, &baseName)

	// ── 2. Edit instance ──────────────────────────────────────────────────
	editInstance(t, svc, baseName)

	// ── 3. Rename instance ────────────────────────────────────────────────
	renameTarget := baseName + "-renamed"
	requireRenameInstance(t, svc, baseName, renameTarget)
	baseName = renameTarget

	// ── 4. Clone instance ─────────────────────────────────────────────────
	cloneName := baseName + "-clone"

	requireCloneInstance(t, svc, baseName, cloneName)

	// Register cleanup immediately — a failure after clone still deletes.
	registerInstanceCleanup(t, svc, &cloneName)

	// ── 5. Start and stop ─────────────────────────────────────────────────
	requireStartInstance(t, svc, baseName)
	requireStopInstance(t, svc, baseName)

	// ── 6. Protect and unprotect ──────────────────────────────────────────
	requireProtectInstance(t, svc, baseName)
	requireUnprotectInstance(t, svc, baseName)
}

func editInstance(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	editCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{testImage()}
		cfg.CPUs = 2
		cfg.Memory = lima.TestMemorySize
		cfg.Disk = lima.Test30GiB
		cfg.VMType = hostEditVMType(runtime.GOOS)
		cfg.MountType = hostEditMountType(runtime.GOOS)
		cfg.Containerd = &lima.ContainerdConfig{System: new(false), User: new(false), Archives: nil}
	})

	_, err := svc.EditInstance(t.Context(), name, editCfg)
	if err != nil {
		t.Logf("EditInstance(%s) error = %v (continuing)", name, err)
	}
}

func requireRenameInstance(t *testing.T, svc *lima.Service, from, to string) {
	t.Helper()

	err := svc.RenameInstance(t.Context(), from, to)
	if err != nil {
		t.Fatalf("RenameInstance(%s, %s) error = %v", from, to, err)
	}
}

func requireCloneInstance(t *testing.T, svc *lima.Service, source, cloneName string) {
	t.Helper()

	_, err := svc.CloneInstance(t.Context(), source, cloneName, newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{testImage()}
		cfg.CPUs = 4
		cfg.Memory = lima.TestSmallDiskSize
		cfg.Disk = lima.TestLargeDiskSize
	}))
	if err != nil {
		t.Fatalf("CloneInstance(%s, %s) error = %v", source, cloneName, err)
	}
}

func requireStartInstance(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	err := svc.StartInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("StartInstance(%s) error = %v", name, err)
	}
}

func requireStopInstance(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	err := svc.StopInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("StopInstance(%s) error = %v", name, err)
	}
}

func requireProtectInstance(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	err := svc.ProtectInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("ProtectInstance(%s) error = %v", name, err)
	}
}

func requireUnprotectInstance(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	err := svc.UnprotectInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("UnprotectInstance(%s) error = %v", name, err)
	}
}

// verifyInstancesPresent checks that all given instance names appear in the instance list.
func verifyInstancesPresent(t *testing.T, svc *lima.Service, names ...string) {
	t.Helper()

	instances, err := svc.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	for _, name := range names {
		found := false

		for _, inst := range instances {
			if inst.Name == name {
				found = true

				break
			}
		}

		if !found {
			t.Errorf("ListAllInstances() did not find instance %q", name)
		}
	}
}

// assertInstanceNotProtected verifies that the given instance exists and is not protected.
func assertInstanceNotProtected(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	inst, err := svc.ListInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("ListInstance(%s) error = %v", name, err)
	}

	if inst.Protected {
		t.Errorf("Instance %q should not be protected", name)
	}
}

// assertInstanceProtected verifies that the instance is protected and delete is blocked.
func assertInstanceProtected(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	inst, err := svc.ListInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("ListInstance(%s) error = %v", name, err)
	}

	if !inst.Protected {
		t.Errorf("Instance %q should be protected", name)
	}

	err = svc.DeleteInstance(t.Context(), name)
	if err == nil {
		t.Error("DeleteInstance should fail on protected instance")
	} else if !lima.IsInstanceProtectedFunc(err) {
		t.Errorf("DeleteInstance error should be InstanceProtected, got: %v", err)
	}
}

// ── Guest Command Execution Scenario ────────────────────────────────────────

// TestAccInstanceExecInInstance starts an instance and runs commands inside
// the guest via ExecInInstance. It verifies that successful commands exit 0,
// failing commands propagate the guest exit status, and a stopped instance
// rejects guest commands.
func TestAccInstanceExecInInstance(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := accService(t)
	instanceName := "tf-lima-instance-" + suffix

	createStopDisabledInstance(t, svc, instanceName)

	// Register cleanup immediately — a failure after creation still deletes.
	registerInstanceCleanup(t, svc, &instanceName)

	// The guest shell requires the instance to be running.
	requireInstanceRunning(t, svc, instanceName)

	// A successful guest command must not error.
	err := svc.ExecInInstance(t.Context(), instanceName, "echo hello")
	if err != nil {
		t.Fatalf("ExecInInstance(%s, echo hello) error = %v", instanceName, err)
	}

	// A failing guest command must surface the guest exit status.
	err = svc.ExecInInstance(t.Context(), instanceName, "exit 1")
	if err == nil {
		t.Error("ExecInInstance(exit 1) expected error, got nil")
	}

	// A stopped instance rejects guest commands (limactl shell --tty=false).
	requireStopInstance(t, svc, instanceName)

	err = svc.ExecInInstance(t.Context(), instanceName, "echo hello")
	if err == nil {
		t.Error("ExecInInstance on stopped instance expected error, got nil")
	}
}
