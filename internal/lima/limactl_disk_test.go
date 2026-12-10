package lima_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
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
				Binary:   testLimactlBinary,
				Stdout:   "",
				Args:     []string{testDiskSubcommand, testSubCommandCreate},
				ExitCode: 1,
				Stderr:   fmt.Sprintf(`time="2026-07-27T07:54:14+02:00" level=fatal msg="%s"`, reason),
				Cause:    errTestExit,
			},
			want: true,
		},
		{
			name: testErrUnrelated,
			err:  errTestSomething,
			want: false,
		},
		{
			name: testErrNil,
			err:  nil,
			want: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := checker(testCase.err)
			if got != testCase.want {
				t.Errorf("%v() = %v, want %v", helpers.TestFnName(checker), got, testCase.want)
			}
		})
	}
}

// ── CreateDisk ───────────────────────────────────────────────────────────────

func TestCreateDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDiskSubcommand: "disk created",
	})

	client := newTestController(t, fakeLimactl)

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

	client := newTestController(t, fakeLimactl)

	err := client.CreateDisk(t.Context(), "mydisk", 536870912, "")
	if err != nil {
		t.Fatalf("CreateDisk() error = %v", err)
	}
}

// TestCreateDisk_CollisionSentinel verifies CreateDisk wraps the limactl
// name collision with ErrDiskExists so consumers match it via errors.Is, and
// leaves unrelated failures unwrapped.
func TestCreateDisk_CollisionSentinel(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("collision wraps ErrDiskExists", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
			"echo 'time=\"2026-12-09T10:00:00Z\" level=fatal msg=\"disk already exists\"' >&2\nexit 1\n")

		client := newTestController(t, fake)

		err := client.CreateDisk(t.Context(), "mydisk", 1073741824, lima.DiskFormatQcow2)
		if err == nil {
			t.Fatal("CreateDisk() expected error, got nil")
		}

		if !errors.Is(err, lima.ErrDiskExists) {
			t.Errorf("CreateDisk() error = %v, want ErrDiskExists", err)
		}
	})

	t.Run("unrelated failure stays unwrapped", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFailingCommand(t, tmpDir, "limactl")

		client := newTestController(t, fake)

		err := client.CreateDisk(t.Context(), "mydisk", 1073741824, lima.DiskFormatQcow2)
		if err == nil {
			t.Fatal("CreateDisk() expected error, got nil")
		}

		if errors.Is(err, lima.ErrDiskExists) {
			t.Errorf("CreateDisk() error = %v, want no ErrDiskExists", err)
		}
	})
}

// ── ResizeDisk ───────────────────────────────────────────────────────────────

func TestResizeDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDiskSubcommand: "disk resized",
	})

	client := newTestController(t, fakeLimactl)

	err := client.ResizeDisk(t.Context(), "mydisk", 2147483648)
	if err != nil {
		t.Fatalf("ResizeDisk() error = %v", err)
	}
}

// TestResizeDisk_ShrinkSentinel verifies ResizeDisk wraps the limactl shrink
// refusal with ErrDiskShrink so consumers match it via errors.Is, and leaves
// unrelated failures unwrapped.
func TestResizeDisk_ShrinkSentinel(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("shrink refusal wraps ErrDiskShrink", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
			"echo 'time=\"2026-12-09T10:00:00Z\" level=fatal msg=\"Disk shrinking is currently unavailable\"' >&2\nexit 1\n")

		client := newTestController(t, fake)

		err := client.ResizeDisk(t.Context(), "mydisk", 536870912)
		if err == nil {
			t.Fatal("ResizeDisk() expected error, got nil")
		}

		if !errors.Is(err, lima.ErrDiskShrink) {
			t.Errorf("ResizeDisk() error = %v, want ErrDiskShrink", err)
		}
	})

	t.Run("unrelated failure stays unwrapped", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFailingCommand(t, tmpDir, "limactl")

		client := newTestController(t, fake)

		err := client.ResizeDisk(t.Context(), "mydisk", 536870912)
		if err == nil {
			t.Fatal("ResizeDisk() expected error, got nil")
		}

		if errors.Is(err, lima.ErrDiskShrink) {
			t.Errorf("ResizeDisk() error = %v, want no ErrDiskShrink", err)
		}
	})
}

// TestResizeDisk_InUseSentinel verifies ResizeDisk wraps the limactl
// in-use refusal — a disk held by a running instance — with ErrDiskInUse
// so consumers match it via errors.Is, keeps the underlying CommandError
// matchable through the dual-%w wrap, and leaves unrelated failures
// unwrapped.
func TestResizeDisk_InUseSentinel(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("in-use refusal wraps ErrDiskInUse", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
			"echo 'time=\"2026-12-09T10:00:00Z\" level=fatal msg=\""+
				"cannot resize disk `d` used by running instance `v`. Please stop the VM instance\"' >&2\nexit 1\n")

		client := newTestController(t, fake)

		err := client.ResizeDisk(t.Context(), "mydisk", 536870912)
		if err == nil {
			t.Fatal("ResizeDisk() expected error, got nil")
		}

		if !errors.Is(err, lima.ErrDiskInUse) {
			t.Errorf("ResizeDisk() error = %v, want ErrDiskInUse", err)
		}

		if _, ok := errors.AsType[*lima.CommandError](err); !ok {
			t.Errorf("ResizeDisk() error = %v, want the underlying CommandError still matchable", err)
		}
	})

	t.Run("unrelated failure stays unwrapped", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFailingCommand(t, tmpDir, "limactl")

		client := newTestController(t, fake)

		err := client.ResizeDisk(t.Context(), "mydisk", 536870912)
		if err == nil {
			t.Fatal("ResizeDisk() expected error, got nil")
		}

		if errors.Is(err, lima.ErrDiskInUse) {
			t.Errorf("ResizeDisk() error = %v, want no ErrDiskInUse", err)
		}
	})
}

// ── DeleteDisk ───────────────────────────────────────────────────────────────

func TestDeleteDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testDiskSubcommand: "disk deleted",
	})

	client := newTestController(t, fakeLimactl)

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

	client := newTestController(t, fakeLimactl)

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

	client := newTestController(t, fakeLimactl)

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

	client := newTestController(t, fakeLimactl)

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
		testDiskListKey: testInvalidJSON,
	})

	client := newTestController(t, fakeLimactl)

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

	client := newTestController(t, fakeLimactl)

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

	client := newTestController(t, fakeLimactl)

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

	testIsFunc(t, lima.IsDiskExistsFunc, lima.ErrDiskExists, "disk already exists")
}

// ── IsDiskShrink ─────────────────────────────────────────────────────────────

func TestIsDiskShrink(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	testIsFunc(t, lima.IsDiskShrinkFunc, lima.ErrDiskShrink, "shrinking not supported")
}

// ── IsDiskInUse ─────────────────────────────────────────────────────────────

// newCommandErrorWithReason builds a *lima.CommandError carrying the given
// logrus-decorated fatal reason on stderr, mirroring testIsFunc's shape.
func newCommandErrorWithReason(args []string, reason string) *lima.CommandError {
	return &lima.CommandError{
		Binary:   testLimactlBinary,
		Stdout:   "",
		Args:     args,
		ExitCode: 1,
		Stderr:   fmt.Sprintf(`time="2026-07-27T07:54:14+02:00" level=fatal msg="%s"`, reason),
		Cause:    errTestExit,
	}
}

// TestIsDiskInUse verifies the matcher covers both limactl in-use refusals —
// the resize refusal for a disk held by a running instance (cmd/limactl/
// disk.go) and the driver's disk-lock refusal on start (pkg/store/disk.go,
// LockForInstance) — and rejects unrelated errors, including a CommandError
// whose reason does not name a held disk.
func TestIsDiskInUse(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "ErrDiskInUse sentinel",
			err:  lima.ErrDiskInUse,
			want: true,
		},
		{
			name: "CommandError with resize refusal",
			err: newCommandErrorWithReason([]string{testDiskSubcommand, "resize"},
				"cannot resize disk `d` used by running instance `v`. Please stop the VM instance"),
			want: true,
		},
		{
			name: "CommandError with disk-lock refusal",
			err: newCommandErrorWithReason([]string{"start", testInstanceName},
				"in use by instance `other`"),
			want: true,
		},
		{
			name: "CommandError with unrelated reason",
			err: newCommandErrorWithReason([]string{"start", testInstanceName},
				"instance not found"),
			want: false,
		},
		{
			name: testErrNil,
			err:  nil,
			want: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := lima.IsDiskInUseFunc(testCase.err)
			if got != testCase.want {
				t.Errorf("IsDiskInUse() = %v, want %v", got, testCase.want)
			}
		})
	}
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

	client := newTestController(t, fakeLimactl)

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

	client := newTestController(t, fakeLimactl)

	_, err := client.ListDisk(t.Context(), "any-disk")
	if err == nil {
		t.Fatal("ListDisk() expected error for failing limactl, got nil")
	}
}
