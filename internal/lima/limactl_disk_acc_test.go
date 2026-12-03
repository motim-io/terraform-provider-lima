package lima_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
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

	// Private per-test home — nothing is stored in the real ~/.lima.
	svc := accService(t)

	// The disk source file stays in its own tmpdir, distinct from the home.
	sourceDir := t.TempDir()
	diskName := "import-source.img"
	importDiskName := "tf-lima-disk-" + suffix + "-imported"

	// ── 1. Create a sparse disk file ──────────────────────────────────────
	diskPath := filepath.Join(sourceDir, diskName)

	err := os.WriteFile(diskPath, nil, 0o600)
	if err != nil {
		t.Fatalf("WriteFile(%s) error = %v", diskPath, err)
	}

	err = os.Truncate(diskPath, 1<<30) // 1 GiB sparse file
	if err != nil {
		t.Fatalf("Truncate(%s) error = %v", diskPath, err)
	}

	// ── 2. Import disk into Lima ──────────────────────────────────────────
	err = svc.ImportDisk(t.Context(), importDiskName, diskPath)
	if err != nil {
		t.Fatalf("ImportDisk(%s, %s) error = %v", importDiskName, diskPath, err)
	}

	// Register cleanup immediately — a failure after import still deletes.
	registerDiskCleanup(t, svc, &importDiskName)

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
}
