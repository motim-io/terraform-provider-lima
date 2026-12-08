package domain_test

import (
	"encoding/json"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// viewConfigFull is a realistic defaulted `limactl list --json` config:
// FillDefault has already filled writable=false, mountPoint=location,
// proto and the nested option blocks.
const viewConfigFull = `{
  "images": [],
  "plain": false,
  "mounts": [
    {
      "location": "/Users/tester",
      "mountPoint": "/Users/tester",
      "writable": false,
      "sshfs": {"cache": true, "followSymlinks": false, "sftpDriver": "builtin"}
    },
    {
      "location": "/mnt/share",
      "mountPoint": "/mnt/share",
      "writable": true,
      "9p": {"securityModel": "none", "protocolVersion": "9p2000", "msize": "8192", "cache": "mmap"},
      "virtiofs": {"queueSize": 128}
    }
  ],
  "portForwards": [
    {
      "guestIPMustBeZero": false,
      "guestIP": "127.0.0.1",
      "guestPort": 8080,
      "hostIP": "127.0.0.1",
      "hostPort": 8080,
      "proto": "tcp",
      "reverse": false,
      "ignore": false,
      "static": true
    }
  ],
  "additionalDisks": [
    {"name": "data", "format": true, "fsType": "ext4", "mount": true, "mountPoint": "/mnt/data"}
  ]
}`

func parseViewConfig(t *testing.T) domain.InstanceConfigView {
	t.Helper()

	var view domain.InstanceConfigView

	err := json.Unmarshal([]byte(viewConfigFull), &view)
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	return view
}

func requireString(t *testing.T, got, want, what string) {
	t.Helper()

	if got != want {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func requireStringPtr(t *testing.T, got *string, want, what string) {
	t.Helper()

	if got == nil || *got != want {
		t.Errorf("%s = %v, want %q", what, got, want)
	}
}

func requireBoolPtr(t *testing.T, got *bool, want bool, what string) {
	t.Helper()

	if got == nil || *got != want {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func requireIntPtr(t *testing.T, got *int, want int, what string) {
	t.Helper()

	if got == nil || *got != want {
		t.Errorf("%s = %v, want %d", what, got, want)
	}
}

func TestInstanceConfigViewPlain(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	view := parseViewConfig(t)

	requireBoolPtr(t, view.Plain, false, "Plain")
}

func TestInstanceConfigViewMounts(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	view := parseViewConfig(t)

	if len(view.Mounts) != 2 {
		t.Fatalf("len(Mounts) = %d, want 2", len(view.Mounts))
	}

	first := view.Mounts[0]
	requireString(t, first.Location, "/Users/tester", "Mounts[0].Location")
	requireStringPtr(t, first.MountPoint, "/Users/tester", "Mounts[0].MountPoint")
	requireBoolPtr(t, first.Writable, false, "Mounts[0].Writable")

	// Nested shapes match Lima's json keys case-insensitively.
	if first.SSHFS == nil {
		t.Fatal("Mounts[0].SSHFS = nil, want populated")
	}

	requireBoolPtr(t, first.SSHFS.Cache, true, "SSHFS.Cache")
	requireBoolPtr(t, first.SSHFS.FollowSymlinks, false, "SSHFS.FollowSymlinks")
	requireStringPtr(t, first.SSHFS.SFTPDriver, "builtin", "SSHFS.SFTPDriver")

	second := view.Mounts[1]
	if second.NineP == nil {
		t.Fatal("Mounts[1].NineP = nil, want populated (json key 9p)")
	}

	requireStringPtr(t, second.NineP.SecurityModel, "none", "NineP.SecurityModel")
	requireStringPtr(t, second.NineP.ProtocolVersion, "9p2000", "NineP.ProtocolVersion")
	requireStringPtr(t, second.NineP.Msize, "8192", "NineP.Msize")
	requireStringPtr(t, second.NineP.Cache, "mmap", "NineP.Cache")

	if second.Virtiofs == nil {
		t.Fatal("Mounts[1].Virtiofs = nil, want populated")
	}

	requireIntPtr(t, second.Virtiofs.QueueSize, 128, "Mounts[1].Virtiofs.QueueSize")
}

func TestInstanceConfigViewPortForwards(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	view := parseViewConfig(t)

	if len(view.PortForwards) != 1 {
		t.Fatalf("len(PortForwards) = %d, want 1", len(view.PortForwards))
	}

	// Lima's wire keys are guestIP/hostIP/guestIPMustBeZero; the view's
	// tagliatelle-compliant tags match them case-insensitively.
	forward := view.PortForwards[0]
	requireIntPtr(t, forward.GuestPort, 8080, "PortForwards[0].GuestPort")
	requireIntPtr(t, forward.HostPort, 8080, "PortForwards[0].HostPort")
	requireString(t, forward.GuestIP, "127.0.0.1", "PortForwards[0].GuestIP")
	requireString(t, forward.HostIP, "127.0.0.1", "PortForwards[0].HostIP")
	requireString(t, forward.Proto, "tcp", "PortForwards[0].Proto")
	requireBoolPtr(t, forward.GuestIPMustBeZero, false, "PortForwards[0].GuestIPMustBeZero")

	if !forward.Static {
		t.Error("PortForwards[0].Static = false, want true")
	}
}

func TestInstanceConfigViewAdditionalDisks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	view := parseViewConfig(t)

	if len(view.AdditionalDisks) != 1 {
		t.Fatalf("len(AdditionalDisks) = %d, want 1", len(view.AdditionalDisks))
	}

	disk := view.AdditionalDisks[0]
	requireString(t, disk.Name, "data", "AdditionalDisks[0].Name")
	requireBoolPtr(t, disk.Format, true, "AdditionalDisks[0].Format")
	requireStringPtr(t, disk.FSType, "ext4", "AdditionalDisks[0].FSType")
	requireBoolPtr(t, disk.Mount, true, "AdditionalDisks[0].Mount")
	requireStringPtr(t, disk.MountPoint, "/mnt/data", "AdditionalDisks[0].MountPoint")
}

func TestInstanceConfigViewSparse(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var view domain.InstanceConfigView

	err := json.Unmarshal([]byte(`{"images": []}`), &view)
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if view.Plain != nil {
		t.Errorf("Plain = %v, want nil", view.Plain)
	}

	if view.Mounts != nil {
		t.Errorf("Mounts = %v, want nil", view.Mounts)
	}

	if view.PortForwards != nil {
		t.Errorf("PortForwards = %v, want nil", view.PortForwards)
	}

	if view.AdditionalDisks != nil {
		t.Errorf("AdditionalDisks = %v, want nil", view.AdditionalDisks)
	}
}

func TestInstanceConfigViewPlainTrue(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var view domain.InstanceConfigView

	err := json.Unmarshal([]byte(`{"images": [], "plain": true}`), &view)
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	requireBoolPtr(t, view.Plain, true, "Plain")
}
