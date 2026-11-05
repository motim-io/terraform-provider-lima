package lima_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

const (
	testDiskSubcommand  = "disk"
	testDiskListKey     = "disk list --json"
	testUnrelatedErr    = "unrelated error"
	testNilErr          = "nil error"
	testDiskInvalidJSON = "not valid json {"
)

var (
	errTestExit      = errors.New("exit status 1")
	errTestSomething = errors.New("something else")
)

// testIsFunc runs a table-driven test for Is* error-checking functions.
func testIsFunc(t *testing.T, checker func(error) bool, sentinel error, reason string) {
	t.Helper()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: sentinel.Error() + " sentinel",
			err:  sentinel,
			want: true,
		},
		{
			name: "CommandError with reason",
			err: &lima.CommandError{
				Binary:   limactl,
				Stdout:   "",
				Args:     []string{testDiskSubcommand, cmdCreate},
				ExitCode: 1,
				Stderr:   fmt.Sprintf(`time="2026-07-27T07:54:14+02:00" level=fatal msg="%s"`, reason),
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

			got := checker(testCase.err)
			if got != testCase.want {
				t.Errorf("%v() = %v, want %v", fnName(checker), got, testCase.want)
			}
		})
	}
}

// fnName returns the name of a function for error messages.
func fnName(v any) string {
	return fmt.Sprintf("%T", v)
}

// ── CreateDisk ───────────────────────────────────────────────────────────────

func TestCreateDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDiskSubcommand: "disk created",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	err := client.CreateDisk(t.Context(), "mydisk", 1073741824, lima.DiskFormatQcow2)
	if err != nil {
		t.Fatalf("CreateDisk() error = %v", err)
	}
}

func TestCreateDisk_NoFormat(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDiskSubcommand: "disk created",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	err := client.CreateDisk(t.Context(), "mydisk", 536870912, "")
	if err != nil {
		t.Fatalf("CreateDisk() error = %v", err)
	}
}

// ── ResizeDisk ───────────────────────────────────────────────────────────────

func TestResizeDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDiskSubcommand: "disk resized",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	err := client.ResizeDisk(t.Context(), "mydisk", 2147483648)
	if err != nil {
		t.Fatalf("ResizeDisk() error = %v", err)
	}
}

// ── DeleteDisk ───────────────────────────────────────────────────────────────

func TestDeleteDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDiskSubcommand: "disk deleted",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	err := client.DeleteDisk(t.Context(), "mydisk")
	if err != nil {
		t.Fatalf("DeleteDisk() error = %v", err)
	}
}

// ── ImportDisk ───────────────────────────────────────────────────────────────

func TestImportDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDiskSubcommand: "disk imported",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	err := client.ImportDisk(t.Context(), "mydisk", "/path/to/disk.img")
	if err != nil {
		t.Fatalf("ImportDisk() error = %v", err)
	}
}

// ── ListAllDisks ─────────────────────────────────────────────────────────────

func TestListAllDisks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	diskListJSON := `{"name":"disk1","size":1073741824,"format":"qcow2",` +
		`"dir":"default","instance":"","instanceDir":"","mountPoint":"","fsType":""}` + "\n" +
		`{"name":"disk2","size":2147483648,"format":"raw","dir":"default",` +
		`"instance":"myvm","instanceDir":"/Users/test/.lima/myvm","mountPoint":"","fsType":""}`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDiskListKey: diskListJSON,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	disks, err := client.ListAllDisks(t.Context())
	if err != nil {
		t.Fatalf("ListAllDisks() error = %v", err)
	}

	if len(disks) != 2 {
		t.Fatalf("ListAllDisks() returned %d disks, want 2", len(disks))
	}

	if disks[0].Name != "disk1" {
		t.Errorf("disks[0].Name = %q, want %q", disks[0].Name, "disk1")
	}

	if disks[1].Name != "disk2" {
		t.Errorf("disks[1].Name = %q, want %q", disks[1].Name, "disk2")
	}

	if disks[1].Instance != "myvm" {
		t.Errorf("disks[1].Instance = %q, want %q", disks[1].Instance, "myvm")
	}
}

func TestListAllDisks_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDiskListKey: "",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	disks, err := client.ListAllDisks(t.Context())
	if err != nil {
		t.Fatalf("ListAllDisks() error = %v", err)
	}

	if len(disks) != 0 {
		t.Errorf("ListAllDisks() returned %d disks, want 0", len(disks))
	}
}

func TestListAllDisks_InvalidJSON(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDiskListKey: testDiskInvalidJSON,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	_, err := client.ListAllDisks(t.Context())
	if err == nil {
		t.Fatal("ListAllDisks() expected error for invalid JSON, got nil")
	}

	if !strings.Contains(err.Error(), "parse Limactl disk list output") {
		t.Errorf("ListAllDisks() error = %v, want error containing 'parse Limactl disk list output'", err)
	}
}

// ── ListDisk ─────────────────────────────────────────────────────────────────

func TestListDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	diskListJSON := `{"name":"target-disk","size":1073741824,"format":"qcow2",` +
		`"dir":"default","instance":"","instanceDir":"","mountPoint":"","fsType":""}` + "\n" +
		`{"name":"other-disk","size":2147483648,"format":"raw","dir":"default",` +
		`"instance":"","instanceDir":"","mountPoint":"","fsType":""}`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDiskListKey: diskListJSON,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	disk, err := client.ListDisk(t.Context(), "target-disk")
	if err != nil {
		t.Fatalf("ListDisk() error = %v", err)
	}

	if disk.Name != "target-disk" {
		t.Errorf("ListDisk() name = %q, want %q", disk.Name, "target-disk")
	}
}

func TestListDisk_NotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	diskListJSON := `{"name":"other-disk","size":1073741824,"format":"qcow2",` +
		`"dir":"default","instance":"","instanceDir":"","mountPoint":"","fsType":""}`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDiskListKey: diskListJSON,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	_, err := client.ListDisk(t.Context(), "nonexistent-disk")
	if err == nil {
		t.Fatal("ListDisk() expected error for nonexistent disk, got nil")
	}

	if !errors.Is(err, lima.ErrDiskNotFound) {
		t.Errorf("ListDisk() error = %v, want ErrDiskNotFound", err)
	}
}

// ── IsDiskExists ─────────────────────────────────────────────────────────────

func TestIsDiskExists(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	testIsFunc(t, lima.IsDiskExists, lima.ErrDiskExists, "disk already exists")
}

// ── IsDiskInUse ──────────────────────────────────────────────────────────────

func TestIsDiskInUse(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	testIsFunc(t, lima.IsDiskInUse, lima.ErrDiskInUse, "disk is in use")
}

// ── IsDiskShrink ─────────────────────────────────────────────────────────────

func TestIsDiskShrink(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	testIsFunc(t, lima.IsDiskShrink, lima.ErrDiskShrink, "shrinking not supported")
}

// ── Disk.InUse ───────────────────────────────────────────────────────────────

func TestDiskInUse(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name     string
		instance string
		want     bool
	}{
		{
			name:     "disk in use",
			instance: "myvm",
			want:     true,
		},
		{
			name:     "disk not in use",
			instance: "",
			want:     false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			disk := lima.Disk{
				Name: "test-disk", Size: 1073741824, Format: lima.DiskFormatQcow2,
				Dir: "default", Instance: testCase.instance, InstanceDir: "",
				MountPoint: "", FSType: "",
			}

			got := disk.InUse()

			if got != testCase.want {
				t.Errorf("Disk.InUse() = %v, want %v", got, testCase.want)
			}
		})
	}
}

// ── ListAllDisks Error ───────────────────────────────────────────────────────

func TestListAllDisks_Error(t *testing.T) {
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

	_, err := client.ListAllDisks(t.Context())
	if err == nil {
		t.Fatal("ListAllDisks() expected error for failing limactl, got nil")
	}
}

// ── ListDisk Error ───────────────────────────────────────────────────────────

func TestListDisk_Error(t *testing.T) {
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

	_, err := client.ListDisk(t.Context(), "any-disk")
	if err == nil {
		t.Fatal("ListDisk() expected error for failing limactl, got nil")
	}
}
