package lima_test

import (
	"context"
	"errors"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/lima"
)

// Per-test Lima home, cleanup, skip-guard, and host-type helpers shared by the acceptance tests.
//
// Every acceptance test builds its Service through accService(), which binds
// the test to a private LIMA_HOME (a short lima-test-* directory under /tmp on
// Unix hosts, or under the per-user temp dir on Windows). Nothing created
// through a Service from accService() is ever stored in the real ~/.lima.
//
// Cleanup is registered immediately after each resource creation and never
// swallows errors: a resource that failed to delete during cleanup is
// reported with t.Errorf. Cleanup functions use context.Background() with a
// short bounded timeout because t.Context() is canceled just before cleanup
// functions run.
const (
	// cleanupTimeout bounds a single cleanup delete so a stuck delete cannot
	// hang the test binary.
	cleanupTimeout = 2 * time.Minute
)

// accHome returns a short private per-test Lima home: under /tmp on Unix
// hosts, under the per-user temp dir (os.TempDir()) on Windows. On Unix,
// t.TempDir() is too long for Lima's socket path limit (UNIX_PATH_MAX=104):
// the socket path is <home>/<instance-name>/ssh.sock.<random>, and Lima
// resolves the default t.TempDir() path through the macOS symlink
// /tmp -> /private/tmp, so no instance name could fit and every instance
// creation would fail. Windows has no /tmp, and Lima uses no UNIX socket
// paths there, so the limit does not apply and os.TempDir() is fine.
// The directory is removed when the test ends; leftovers are swept by
// TestMain.
func accHome(t *testing.T) string {
	t.Helper()

	// A lint rule (usetesting) requires t.TempDir() in tests; it is exempted
	// for the acceptance test files only. See the exclusions section in
	// .golangci.yaml.
	dir := "/tmp"
	if runtime.GOOS == "windows" {
		// Windows has no /tmp. The UNIX socket path limit that forces /tmp on
		// macOS does not apply there (Lima uses no UNIX sockets on Windows),
		// so the per-user temp dir is fine.
		dir = os.TempDir()
	}

	home, err := os.MkdirTemp(dir, "lima-test-")
	if err != nil {
		t.Fatalf("create per-test Lima home: %v", err)
	}

	t.Cleanup(func() {
		_ = os.RemoveAll(home)
	})

	return home
}

// accService returns a Service backed by a private per-test Lima home.
func accService(t *testing.T) *lima.Service {
	t.Helper()

	return lima.NewDefaultServiceWith(lima.NewDefaultServiceOptions{
		Path:         "",
		Home:         accHome(t),
		Timeout:      0,
		StartTimeout: 0,
		Environment:  nil,
		NamePrefix:   "",
		Transport:    nil,
	})
}

// registerInstanceCleanup registers a cleanup that deletes instance *name.
// The cleanup is a no-op when the instance is already gone, and reports real
// delete failures via t.Errorf.
func registerInstanceCleanup(t *testing.T, svc *lima.Service, name *string) {
	t.Helper()

	t.Cleanup(func() {
		resourceName := *name
		if resourceName == "" {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()

		_, err := svc.ListInstance(ctx, resourceName)
		if err != nil {
			if errors.Is(err, lima.ErrInstanceNotFound) {
				return
			}

			t.Errorf("cleanup: ListInstance(%s) error = %v", resourceName, err)

			return
		}

		err = svc.DeleteInstance(ctx, resourceName)
		if err != nil {
			t.Errorf("cleanup: DeleteInstance(%s) error = %v", resourceName, err)
		}
	})
}

// registerDiskCleanup registers a cleanup that deletes disk *name.
// The cleanup is a no-op when the disk is already gone, and reports real
// delete failures via t.Errorf.
func registerDiskCleanup(t *testing.T, svc *lima.Service, name *string) {
	t.Helper()

	t.Cleanup(func() {
		resourceName := *name
		if resourceName == "" {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()

		_, err := svc.ListDisk(ctx, resourceName)
		if err != nil {
			if errors.Is(err, lima.ErrDiskNotFound) {
				return
			}

			t.Errorf("cleanup: ListDisk(%s) error = %v", resourceName, err)

			return
		}

		err = svc.DeleteDisk(ctx, resourceName)
		if err != nil {
			t.Errorf("cleanup: DeleteDisk(%s) error = %v", resourceName, err)
		}
	})
}

// registerNetworkCleanup registers a cleanup that deletes network *name.
// The cleanup is a no-op when the network is already gone, and reports real
// delete failures via t.Errorf.
func registerNetworkCleanup(t *testing.T, svc *lima.Service, name *string) {
	t.Helper()

	t.Cleanup(func() {
		resourceName := *name
		if resourceName == "" {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()

		_, err := svc.ListNetwork(ctx, resourceName)
		if err != nil {
			if errors.Is(err, lima.ErrNetworkNotFound) {
				return
			}

			t.Errorf("cleanup: ListNetwork(%s) error = %v", resourceName, err)

			return
		}

		err = svc.DeleteNetwork(ctx, resourceName)
		if err != nil {
			t.Errorf("cleanup: DeleteNetwork(%s) error = %v", resourceName, err)
		}
	})
}

// registerInstanceCleanupWithUnprotect registers a cleanup that unprotects
// the instance (if it is protected) and deletes it. The cleanup is a no-op
// when the instance is already gone and reports real failures via t.Errorf.
func registerInstanceCleanupWithUnprotect(t *testing.T, svc *lima.Service, name *string) {
	t.Helper()

	t.Cleanup(func() {
		resourceName := *name
		if resourceName == "" {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()

		inst, err := svc.ListInstance(ctx, resourceName)
		if err != nil {
			if errors.Is(err, lima.ErrInstanceNotFound) {
				return
			}

			t.Errorf("cleanup: ListInstance(%s) error = %v", resourceName, err)

			return
		}

		if inst.Protected {
			err = svc.UnprotectInstance(ctx, resourceName)
			if err != nil {
				t.Errorf("cleanup: UnprotectInstance(%s) error = %v", resourceName, err)
			}
		}

		err = svc.DeleteInstance(ctx, resourceName)
		if err != nil {
			t.Errorf("cleanup: DeleteInstance(%s) error = %v", resourceName, err)
		}
	})
}

// requireVZ skips the test unless the Virtualization.framework driver is
// available. VZ is macOS-only; Linux hosts run Lima through QEMU, so a VZ
// scenario cannot exist there.
func requireVZ(t *testing.T) {
	t.Helper()

	if runtime.GOOS != testGoOSDarwin {
		t.Skip("skipping VZ test (Virtualization.framework is macOS-only)")
	}
}

// hostEditVMType returns the VM type an acceptance-test edit should set for a
// host OS: VZ on macOS (exercising the vz path), the zero value elsewhere —
// omitempty drops the field and limactl edit preserves the instance's
// host-native type (qemu on Linux).
func hostEditVMType(goos string) lima.InstanceType {
	if goos == testGoOSDarwin {
		return lima.InstanceTypeVZ
	}

	return ""
}

// hostEditMountType returns the mount type an acceptance-test edit should set
// for a host OS: reverse-sshfs on macOS, the zero value elsewhere (the field
// is omitted and the instance's host-native mount is preserved).
func hostEditMountType(goos string) lima.MountType {
	if goos == testGoOSDarwin {
		return lima.MountTypeReverseSSHFS
	}

	return ""
}
