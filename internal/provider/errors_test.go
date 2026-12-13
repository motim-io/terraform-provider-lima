package provider_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// Strings the dedicated-diagnostics table pins or reuses; the same literals
// appear in other test files, so they live here as constants (goconst).
// testSummaryRemoteLimactlNotFound is the dedicated summary the arm returns;
// testFallbackCreateInstance is a caller summary the arms must replace;
// testImportIDShape is the host-qualified import-ID shape the import hints
// must show.
const (
	testSummaryRemoteLimactlNotFound = "Remote limactl Not Found"
	testFallbackCreateInstance       = "Unable to Create Instance"
	testImportIDShape                = "<host>/<name>"
)

func TestServiceErrorSSHTransport(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	summary, detail := limaProvider.ServiceError(
		fmt.Errorf("ssh: exit 255: %w", domain.ErrSSHTransport), "Unable to Read Instance")

	if summary != testSummarySSHTransport {
		t.Errorf("summary = %q, want %q", summary, testSummarySSHTransport)
	}

	for _, fragment := range []string{"ssh: exit 255", "SSH", "limactl"} {
		if !strings.Contains(detail, fragment) {
			t.Errorf("detail = %q, want it to contain %q", detail, fragment)
		}
	}
}

func TestServiceErrorRemoteLimactlNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	summary, detail := limaProvider.ServiceError(
		fmt.Errorf("probe chain exhausted: %w", domain.ErrRemoteLimactlNotFound),
		"Unable to Create Instance")

	if summary != "Remote limactl Not Found" {
		t.Errorf("summary = %q, want %q", summary, "Remote limactl Not Found")
	}

	if !strings.Contains(detail, "limactl_path") {
		t.Errorf("detail = %q, want the limactl_path remedy", detail)
	}

	// The version hint must render the domain floor, not a hardcoded copy:
	// raising domain.MinLimactlVersion updates this message automatically.
	if !strings.Contains(detail, domain.MinLimactlVersion) {
		t.Errorf("detail = %q, want the domain version floor %q",
			detail, domain.MinLimactlVersion)
	}
}

func TestServiceErrorInstanceBroken(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	summary, detail := limaProvider.ServiceError(
		fmt.Errorf("wait: %w (instance %q)", domain.ErrInstanceBroken, "tf-lima-x"),
		"Unable to Delete Instance")

	if summary != "Instance Broken" {
		t.Errorf("summary = %q, want %q", summary, "Instance Broken")
	}

	for _, fragment := range []string{"failed to come up", "limactl list", "limactl logs"} {
		if !strings.Contains(detail, fragment) {
			t.Errorf("detail = %q, want it to contain %q", detail, fragment)
		}
	}
}

// serviceErrorCase pins one row of the serviceError table: a
// sentinel-wrapped error, the caller's fallback summary (which a dedicated
// arm must replace), the exact summary the arm must return, and the remedy
// fragments its detail must contain.
type serviceErrorCase struct {
	name      string
	err       error
	fallback  string
	wantSum   string
	wantFrags []string
}

func serviceErrorCases() []serviceErrorCase {
	return []serviceErrorCase{
		// Regression rows: the three pre-existing dedicated cases keep their
		// summaries and remedies untouched.
		{
			name: "ssh transport", err: fmt.Errorf("ssh: exit 255: %w", domain.ErrSSHTransport),
			fallback: "Unable to Read Instance", wantSum: "SSH Transport Error",
			wantFrags: []string{"ssh: exit 255", "limactl"},
		},
		{
			name:     "remote limactl not found",
			err:      fmt.Errorf("probe chain exhausted: %w", domain.ErrRemoteLimactlNotFound),
			fallback: testFallbackCreateInstance, wantSum: testSummaryRemoteLimactlNotFound,
			wantFrags: []string{"probe chain exhausted", "limactl_path"},
		},
		{
			name: "instance broken", err: fmt.Errorf("wait: %w", domain.ErrInstanceBroken),
			fallback: "Unable to Delete Instance", wantSum: "Instance Broken",
			wantFrags: []string{"wait:", "limactl list"},
		},
		// New rows: dedicated diagnostics for the error-hints plan. Each
		// detail keeps the original error text (which names the holder /
		// colliding resource) and appends the remedy.
		{
			name: "disk in use", err: fmt.Errorf("resize of %s: %w", diskName, domain.ErrDiskInUse),
			fallback: "Unable to Resize Disk", wantSum: "Disk In Use",
			wantFrags: []string{"resize of " + diskName, "stop the holding instance"},
		},
		{
			name:     "disk exists",
			err:      fmt.Errorf("limactl disk create %s: %w", diskName, domain.ErrDiskExists),
			fallback: "Unable to Create Disk", wantSum: "Disk Already Exists",
			wantFrags: []string{"limactl disk create", "terraform import lima_disk", testImportIDShape},
		},
		{
			name:     "instance exists",
			err:      fmt.Errorf("limactl start %s: %w", instanceName, domain.ErrInstanceExists),
			fallback: testFallbackCreateInstance, wantSum: "Instance Already Exists",
			wantFrags: []string{"limactl start", "terraform import lima_instance", testImportIDShape},
		},
		{
			name:     "network exists",
			err:      fmt.Errorf("limactl network create %s: %w", netName, domain.ErrNetworkExists),
			fallback: "Unable to Create Network", wantSum: "Network Already Exists",
			wantFrags: []string{"limactl network create", "terraform import lima_network", testImportIDShape},
		},
		{
			name: "disk shrink refused", err: fmt.Errorf("resize of %s: %w", diskName, domain.ErrDiskShrink),
			fallback: "Unable to Resize Disk", wantSum: "Disk Shrink Refused",
			wantFrags: []string{"resize of " + diskName, "recreate the resource"},
		},
		{
			name:     "instance protected",
			err:      fmt.Errorf("delete of %s: %w", instanceName, domain.ErrInstanceProtected),
			fallback: "Unable to Delete Instance", wantSum: "Instance Protected",
			wantFrags: []string{"delete of " + instanceName, "unprotect"},
		},
	}
}

func TestServiceErrorDedicatedDiagnostics(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, testCase := range serviceErrorCases() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			summary, detail := limaProvider.ServiceError(testCase.err, testCase.fallback)

			if summary != testCase.wantSum {
				t.Errorf("summary = %q, want %q", summary, testCase.wantSum)
			}

			for _, frag := range testCase.wantFrags {
				if !strings.Contains(detail, frag) {
					t.Errorf("detail = %q, want it to contain %q", detail, frag)
				}
			}
		})
	}
}

func TestServiceErrorGenericPassthrough(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	summary, detail := limaProvider.ServiceError(errFakeOp, "Unable to Delete Disk")

	if summary != "Unable to Delete Disk" {
		t.Errorf("summary = %q, want %q", summary, "Unable to Delete Disk")
	}

	if detail != errFakeOp.Error() {
		t.Errorf("detail = %q, want %q", detail, errFakeOp.Error())
	}
}
