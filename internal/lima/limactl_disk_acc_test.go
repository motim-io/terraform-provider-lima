package lima_test

import (
	"os"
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
	diskName := "import-source.img"
	diskPath := filepath.Join(tmpDir, diskName)
	importDiskName := "tf-lima-disk-" + suffix + "-imported"

	// ── 1. Create a sparse disk file ──────────────────────────────────────
	f, err := os.OpenFile(filepath.Join(tmpDir, diskName), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatalf("Create(%s) error = %v", diskPath, err)
	}

	err = f.Truncate(1 << 30) // 1 GiB
	if err != nil {
		t.Fatalf("Truncate error = %v", err)
	}

	err = f.Close()
	if err != nil {
		t.Fatalf("Close error = %v", err)
	}

	// ── 2. Import disk into Lima ──────────────────────────────────────────
	err = svc.ImportDisk(t.Context(), importDiskName, diskPath)
	if err != nil {
		t.Fatalf("ImportDisk(%s, %s) error = %v", importDiskName, diskPath, err)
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
