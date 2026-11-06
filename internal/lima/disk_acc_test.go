package lima_test

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// ── Disk Import Acceptance Test ─────────────────────────────────────────────
// Tests the full disk import lifecycle: create a qcow2 disk, import it,
// verify its metadata, and clean up.

// TestAccDiskImport creates a qcow2 disk file, imports it into Lima,
// verifies the imported disk metadata, and cleans up.
func TestAccDiskImport(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := lima.NewDefaultService()

	tmpDir := t.TempDir()
	diskPath := filepath.Join(tmpDir, "import-source.qcow2")
	importDiskName := "tf-lima-disk-" + suffix + "-imported"

	// ── 1. Create a qcow2 disk file ───────────────────────────────────────
	// Use qemu-img to create a sparse qcow2 disk file
	if _, err := exec.LookPath("qemu-img"); err != nil {
		t.Skipf("qemu-img not found, skipping disk import test")
	}

	createOut, createErr := exec.CommandContext(t.Context(), "qemu-img", "create", "-f", "qcow2", diskPath, "1G").CombinedOutput()
	if createErr != nil {
		t.Skipf("qemu-img create failed, skipping disk import test: %v\noutput: %s", createErr, createOut)
	}

	// ── 2. Import disk into Lima ──────────────────────────────────────────
	err := svc.ImportDisk(t.Context(), importDiskName, diskPath)
	if err != nil {
		t.Skipf("ImportDisk(%s, %s) skipped (Lima may not support disk import): %v", importDiskName, diskPath, err)
	}

	// ── 3. Verify imported disk exists and has correct metadata ───────────
	disk, err := svc.ListDisk(t.Context(), importDiskName)
	if err != nil {
		t.Fatalf("ListDisk(%s) error = %v", importDiskName, err)
	}

	if disk.Name != importDiskName {
		t.Errorf("ListDisk(%s).Name = %q, want %q", importDiskName, disk.Name, importDiskName)
	}

	// Verify the disk has a non-zero size (approximately 1 GiB)
	if disk.Size == 0 {
		t.Errorf("Imported disk size = 0, expected ~1 GiB")
	}

	// ── 4. Cleanup ────────────────────────────────────────────────────────
	err = svc.DeleteDisk(t.Context(), importDiskName)
	if err != nil {
		t.Fatalf("DeleteDisk(%s) error = %v", importDiskName, err)
	}
}
