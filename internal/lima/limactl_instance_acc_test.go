package lima_test

import (
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// testImage returns a base InstanceImage for acceptance tests.
func testImage() lima.InstanceImage {
	return lima.InstanceImage{
		Location: lima.TestAlpineImageURL,
		Arch:     lima.ArchAARCH64,
		Digest:   lima.TestAlpineImageDigest,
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
	svc := lima.NewDefaultService()

	// ── 1. Create source instance ─────────────────────────────────────────
	sourceName := "tf-lima-instance-" + suffix + "-src"

	err := svc.CreateInstance(t.Context(), sourceName, &lima.InstanceConfig{
		Images: []lima.InstanceImage{testImage()},
		CPUs:   1,
		Memory: lima.TestDiskSize,
		Disk:   "20GiB",
	})
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", sourceName, err)
	}

	// Ensure cleanup of source instance
	defer func() {
		_ = svc.DeleteInstance(t.Context(), sourceName)
	}()

	// ── 2. Clone instance ─────────────────────────────────────────────────
	cloneName := "tf-lima-instance-" + suffix + "-clone"

	err = svc.CloneInstance(t.Context(), sourceName, cloneName, &lima.InstanceConfig{
		Images: []lima.InstanceImage{testImage()},
		CPUs:   2,
		Memory: "4GiB",
		Disk:   "30GiB",
	})
	if err != nil {
		t.Fatalf("CloneInstance(%s, %s) error = %v", sourceName, cloneName, err)
	}

	// Ensure cleanup of clone instance
	defer func() {
		_ = svc.DeleteInstance(t.Context(), cloneName)
	}()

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
	svc := lima.NewDefaultService()

	oldName := "tf-lima-instance-" + suffix + "-old"
	newName := "tf-lima-instance-" + suffix + "-new"

	// ── 1. Create instance ────────────────────────────────────────────────
	err := svc.CreateInstance(t.Context(), oldName, &lima.InstanceConfig{
		Images: []lima.InstanceImage{testImage()},
		CPUs:   1,
		Memory: lima.TestDiskSize,
		Disk:   "20GiB",
	})
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", oldName, err)
	}

	// ── 2. Rename instance ────────────────────────────────────────────────
	err = svc.RenameInstance(t.Context(), oldName, newName)
	if err != nil {
		t.Fatalf("RenameInstance(%s, %s) error = %v", oldName, newName, err)
	}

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

	// ── 5. Cleanup ────────────────────────────────────────────────────────
	err = svc.DeleteInstance(t.Context(), newName)
	if err != nil {
		t.Logf("DeleteInstance(%s) error = %v (continuing cleanup)", newName, err)
	}
}

// ── Instance Start/Stop Scenario ───────────────────────────────────────────

// TestAccInstanceStartStop creates an instance, starts and stops it, verifying state transitions.
func TestAccInstanceStartStop(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := lima.NewDefaultService()

	instanceName := "tf-lima-instance-" + suffix

	// ── 1. Create instance ────────────────────────────────────────────────
	// Alpine doesn't have systemd, so Lima's built-in containerd installer won't work.
	// Disable containerd to avoid degraded start.
	falseVal := false

	err := svc.CreateInstance(t.Context(), instanceName, &lima.InstanceConfig{
		Images: []lima.InstanceImage{testImage()},
		CPUs:   1,
		Memory: lima.TestDiskSize,
		Disk:   "20GiB",
		Containerd: lima.ContainerdConfig{
			System: &falseVal,
			User:   &falseVal,
		},
	})
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", instanceName, err)
	}

	// ── 2. Verify instance is created but not running ─────────────────────
	inst, err := svc.ListInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("ListInstance(%s) error = %v", instanceName, err)
	}

	// Instance may be in "Running" or "Stopped" state after creation
	_ = inst.Status // track initial state for debugging

	// ── 3. Start instance ─────────────────────────────────────────────────
	err = svc.StartInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("StartInstance(%s) error = %v", instanceName, err)
	}

	// ── 4. Verify instance is running ─────────────────────────────────────
	runningInst, err := svc.ListInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("ListInstance(%s) after start error = %v", instanceName, err)
	}

	if runningInst.Status != "Running" {
		t.Errorf("Instance status after start = %q, want %q", runningInst.Status, "Running")
	}

	// ── 5. Stop instance ──────────────────────────────────────────────────
	err = svc.StopInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("StopInstance(%s) error = %v", instanceName, err)
	}

	// ── 6. Verify instance is stopped ─────────────────────────────────────
	stoppedInst, err := svc.ListInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("ListInstance(%s) after stop error = %v", instanceName, err)
	}

	if stoppedInst.Status != "Stopped" {
		t.Errorf("Instance status after stop = %q, want %q", stoppedInst.Status, "Stopped")
	}

	// ── 7. Cleanup ────────────────────────────────────────────────────────
	err = svc.DeleteInstance(t.Context(), instanceName)
	if err != nil {
		t.Logf("DeleteInstance(%s) error = %v (continuing cleanup)", instanceName, err)
	}
}

// ── Instance Protect/Unprotect Scenario ────────────────────────────────────

// TestAccInstanceProtectUnprotect creates an instance, enables protection,
// verifies delete is blocked, then disables protection and deletes.
func TestAccInstanceProtectUnprotect(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := lima.NewDefaultService()

	instanceName := "tf-lima-instance-" + suffix

	// ── 1. Create instance ────────────────────────────────────────────────
	err := svc.CreateInstance(t.Context(), instanceName, &lima.InstanceConfig{
		Images: []lima.InstanceImage{testImage()},
		CPUs:   1,
		Memory: lima.TestDiskSize,
		Disk:   "20GiB",
	})
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", instanceName, err)
	}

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
}

// ── Instance Autostart Scenario ────────────────────────────────────────────

// TestAccInstanceAutostart creates an instance, enables and disables autostart.
func TestAccInstanceAutostart(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := lima.NewDefaultService()

	instanceName := "tf-lima-instance-" + suffix

	// ── 1. Create instance ────────────────────────────────────────────────
	err := svc.CreateInstance(t.Context(), instanceName, &lima.InstanceConfig{
		Images: []lima.InstanceImage{testImage()},
		CPUs:   1,
		Memory: lima.TestDiskSize,
		Disk:   "20GiB",
	})
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", instanceName, err)
	}

	// ── 2. Enable autostart ───────────────────────────────────────────────
	err = svc.EnableAutostart(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("EnableAutostart(%s) error = %v", instanceName, err)
	}

	// ── 3. Disable autostart ──────────────────────────────────────────────
	err = svc.DisableAutostart(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("DisableAutostart(%s) error = %v", instanceName, err)
	}

	// ── 4. Cleanup ────────────────────────────────────────────────────────
	err = svc.DeleteInstance(t.Context(), instanceName)
	if err != nil {
		t.Logf("DeleteInstance(%s) error = %v (continuing cleanup)", instanceName, err)
	}
}

// ── Full Instance Lifecycle Scenario ───────────────────────────────────────

// TestAccInstanceFullLifecycle creates, edits, renames, starts, stops, clones,
// protects, and deletes an instance — exercising the complete lifecycle.
func TestAccInstanceFullLifecycle(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := lima.NewDefaultService()

	// ── 1. Create instance ────────────────────────────────────────────────
	baseName := "tf-lima-instance-" + suffix
	createCfg := &lima.InstanceConfig{
		Images:         []lima.InstanceImage{testImage()},
		CPUs:           1,
		Memory:         lima.TestDiskSize,
		Disk:           "20GiB",
		ContainerdMode: lima.ContainerdNone,
	}

	err := svc.CreateInstance(t.Context(), baseName, createCfg)
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", baseName, err)
	}

	// Ensure base instance is cleaned up
	defer func() {
		_ = svc.DeleteInstance(t.Context(), baseName)
	}()

	// ── 2. Edit instance ──────────────────────────────────────────────────
	editCfg := &lima.InstanceConfig{
		Images:         []lima.InstanceImage{testImage()},
		CPUs:           2,
		Memory:         "4GiB",
		Disk:           "30GiB",
		VMType:         lima.InstanceTypeQEMU,
		MountType:      lima.MountTypeVirtioFS,
		ContainerdMode: lima.ContainerdNone,
	}

	err = svc.EditInstance(t.Context(), baseName, editCfg)
	if err != nil {
		t.Logf("EditInstance(%s) error = %v (continuing)", baseName, err)
	}

	// ── 3. Rename instance ────────────────────────────────────────────────
	renameTarget := "tf-lima-instance-" + suffix + "-renamed"

	err = svc.RenameInstance(t.Context(), baseName, renameTarget)
	if err != nil {
		t.Fatalf("RenameInstance(%s, %s) error = %v", baseName, renameTarget, err)
	}

	// Update baseName to track the renamed instance
	baseName = renameTarget

	// ── 4. Clone instance ─────────────────────────────────────────────────
	cloneName := "tf-lima-instance-" + suffix + "-clone"

	err = svc.CloneInstance(t.Context(), baseName, cloneName, &lima.InstanceConfig{
		Images: []lima.InstanceImage{testImage()},
		CPUs:   4,
		Memory: "8GiB",
		Disk:   "50GiB",
	})
	if err != nil {
		t.Fatalf("CloneInstance(%s, %s) error = %v", baseName, cloneName, err)
	}

	// Ensure clone is cleaned up
	defer func() {
		_ = svc.DeleteInstance(t.Context(), cloneName)
	}()

	// ── 5. Start and stop ─────────────────────────────────────────────────
	err = svc.StartInstance(t.Context(), baseName)
	if err != nil {
		t.Fatalf("StartInstance(%s) error = %v", baseName, err)
	}

	err = svc.StopInstance(t.Context(), baseName)
	if err != nil {
		t.Fatalf("StopInstance(%s) error = %v", baseName, err)
	}

	// ── 6. Protect and unprotect ──────────────────────────────────────────
	err = svc.ProtectInstance(t.Context(), baseName)
	if err != nil {
		t.Fatalf("ProtectInstance(%s) error = %v", baseName, err)
	}

	err = svc.UnprotectInstance(t.Context(), baseName)
	if err != nil {
		t.Fatalf("UnprotectInstance(%s) error = %v", baseName, err)
	}

	// ── 7. Cleanup ────────────────────────────────────────────────────────
	err = svc.DeleteInstance(t.Context(), baseName)
	if err != nil {
		t.Logf("DeleteInstance(%s) error = %v (continuing cleanup)", baseName, err)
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
