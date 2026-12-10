package provider_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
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
