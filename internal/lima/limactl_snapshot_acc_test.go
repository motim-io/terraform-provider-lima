package lima_test

import (
	"errors"
	"os/exec"
	"runtime"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// ── Snapshot Support Probe ──────────────────────────────────────────────────

// requireQemuSnapshots skips the test unless the QEMU tools that back Lima's
// snapshot support are installed. The QEMU driver manages qcow2 snapshots
// through qemu-img, and its toolchain additionally requires the
// qemu-system-<arch> emulator binary.
func requireQemuSnapshots(t *testing.T) {
	t.Helper()

	_, err := exec.LookPath("qemu-img")
	if err != nil {
		t.Skipf("qemu-img not found: %v", err)
	}

	qemuSystem := "qemu-system-" + testQemuArch(runtime.GOARCH)

	_, err = exec.LookPath(qemuSystem)
	if err != nil {
		t.Skipf("%s not found: %v", qemuSystem, err)
	}
}

// testQemuArch maps a Go architecture to the qemu-system binary suffix.
// QEMU names its emulators after its own conventions — x86_64 and aarch64,
// not Go's amd64/arm64 — while other architectures share the Go name.
func testQemuArch(goarch string) string {
	if goarch == "amd64" {
		return testArchX86_64
	}

	if goarch == "arm64" {
		return testArchAARCH64
	}

	return goarch
}

// newSnapshotTestConfig returns the Alpine instance config used by the
// snapshot acceptance tests, forced to the given VM backend. Containerd is
// disabled so the instance boots cleanly on Alpine, which has no systemd.
func newSnapshotTestConfig(vmType lima.InstanceType) *lima.InstanceConfig {
	falseVal := false

	return newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 1
		cfg.Memory = lima.TestMemorySize
		cfg.Disk = lima.TestDiskSize
		cfg.VMType = vmType
		cfg.Containerd = &lima.ContainerdConfig{
			System:   &falseVal,
			User:     &falseVal,
			Archives: nil,
		}
	})
}

// ── Snapshot Lifecycle Scenario ─────────────────────────────────────────────

// TestAccSnapshotLifecycle creates a QEMU instance, takes a snapshot,
// verifies it is listed and resolvable by tag, then deletes it.
func TestAccSnapshotLifecycle(t *testing.T) {
	helpers.SkipTestAcc(t)
	requireQemuSnapshots(t)
	t.Parallel()

	svc := accService(t)

	suffix := randomSuffix()
	instanceName := "tf-lima-instance-" + suffix + "-snap"
	tag := "tf-lima-snapshot-" + suffix

	createTestInstance(t, svc, instanceName, newSnapshotTestConfig(lima.InstanceTypeQEMU))

	snap := createSnapshotAndVerify(t, svc, instanceName, tag)

	// ── Delete and verify ────────────────────────────────────────────────
	deleteSnapshotAndVerify(t, svc, instanceName, snap.ID)
}

// TestAccSnapshotLifecycleRunning boots a QEMU instance and snapshots it while
// the VM is running, exercising the QEMU monitor savevm path. It verifies the
// snapshot is listed and resolvable by tag, then deletes it.
func TestAccSnapshotLifecycleRunning(t *testing.T) {
	helpers.SkipTestAcc(t)
	requireQemuSnapshots(t)
	t.Parallel()

	svc := accService(t)

	suffix := randomSuffix()
	instanceName := "tf-lima-instance-" + suffix + "-run"
	tag := "tf-lima-snapshot-" + suffix

	createTestInstance(t, svc, instanceName, newSnapshotTestConfig(lima.InstanceTypeQEMU))
	requireInstanceRunning(t, svc, instanceName)

	snap := createSnapshotAndVerify(t, svc, instanceName, tag)

	// ── Delete and verify ────────────────────────────────────────────────
	deleteSnapshotAndVerify(t, svc, instanceName, snap.ID)
}

// createSnapshotAndVerify creates a snapshot, verifies the instance lists it
// exactly once under the given tag, and resolves it by tag. It returns the
// resolved snapshot.
func createSnapshotAndVerify(t *testing.T, svc *lima.Service, instanceName, tag string) lima.Snapshot {
	t.Helper()

	// ── Create the snapshot ──────────────────────────────────────────────
	err := svc.CreateSnapshot(t.Context(), instanceName, tag)
	if err != nil {
		t.Fatalf("CreateSnapshot() error = %v", err)
	}

	// ── The snapshot is listed ───────────────────────────────────────────
	snapshots, err := svc.ListSnapshots(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("ListSnapshots() error = %v", err)
	}

	if len(snapshots) != 1 {
		t.Fatalf("ListSnapshots() returned %d snapshots, want 1", len(snapshots))
	}

	if snapshots[0].Tag != tag {
		t.Errorf("ListSnapshots() tag = %q, want %q", snapshots[0].Tag, tag)
	}

	// ── The snapshot is resolvable by tag ────────────────────────────────
	snap, err := svc.FindSnapshotByTag(t.Context(), instanceName, tag)
	if err != nil {
		t.Fatalf("FindSnapshotByTag() error = %v", err)
	}

	if snap.ID == "" {
		t.Fatal("FindSnapshotByTag() returned an empty snapshot ID")
	}

	return snap
}

// deleteSnapshotAndVerify deletes the snapshot by ID, checks the instance no
// longer lists it, and confirms that deleting it again maps to
// ErrSnapshotNotFound.
func deleteSnapshotAndVerify(t *testing.T, svc *lima.Service, instanceName, snapshotID string) {
	t.Helper()

	err := svc.DeleteSnapshot(t.Context(), instanceName, snapshotID)
	if err != nil {
		t.Fatalf("DeleteSnapshot() error = %v", err)
	}

	snapshots, err := svc.ListSnapshots(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("ListSnapshots() after delete error = %v", err)
	}

	if len(snapshots) != 0 {
		t.Errorf("ListSnapshots() after delete returned %d snapshots, want 0", len(snapshots))
	}

	err = svc.DeleteSnapshot(t.Context(), instanceName, snapshotID)
	if err == nil {
		t.Fatal("DeleteSnapshot() for a deleted snapshot expected error, got nil")
	}

	if !errors.Is(err, lima.ErrSnapshotNotFound) {
		t.Errorf("DeleteSnapshot() error = %v, want ErrSnapshotNotFound", err)
	}
}

// ── Unsupported Backend Scenario ────────────────────────────────────────────

// TestAccSnapshotUnsupportedOnVZ verifies that a Virtualization.framework
// instance fails with ErrSnapshotUnsupported: the vz driver returns
// "unimplemented" for every snapshot operation, which the service maps to a
// sentinel error with a QEMU hint.
func TestAccSnapshotUnsupportedOnVZ(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	suffix := randomSuffix()
	instanceName := "tf-lima-instance-" + suffix + "-vz"

	createTestInstance(t, svc, instanceName, newSnapshotTestConfig(lima.InstanceTypeVZ))

	err := svc.CreateSnapshot(t.Context(), instanceName, "tf-lima-snapshot-"+suffix)
	if err == nil {
		t.Fatal("CreateSnapshot() on a vz instance expected error, got nil")
	}

	if !errors.Is(err, lima.ErrSnapshotUnsupported) {
		t.Errorf("CreateSnapshot() error = %v, want ErrSnapshotUnsupported", err)
	}
}
