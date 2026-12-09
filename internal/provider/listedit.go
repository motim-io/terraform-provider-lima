package provider

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// List-edit helpers: identity matching and view→declared conversions shared
// by the edit no-op guard and the drift reconciliation. The comparison itself
// lives in listmatch.go (the single source of truth); the live config Lima
// reports is DEFAULTED and template-merged, so every comparison works on
// DECLARED fields only — Lima's defaults must never leak into Terraform state.

// normalizeMountLocation tilde-expands and cleans a mount location the way
// Lima does when it loads the config. Home-dir errors fall back to the raw
// input (both sides then simply compare unexpanded).
func normalizeMountLocation(loc string) string {
	if strings.HasPrefix(loc, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			loc = filepath.Join(home, loc[1:])
		}
	}

	return filepath.Clean(loc)
}

// mountIdentity is Lima's own notion of mount identity: the normalized
// location (matching on the full tuple would double-mount or block unrelated
// changes when an entry was modified outside Terraform).
func mountIdentity(mount domain.MountShape) string {
	return normalizeMountLocation(mount.Location)
}

func mountViewIdentity(view domain.MountView) string {
	return normalizeMountLocation(view.Location)
}

// portForwardIdentity prefers the guest socket, then the guest port, then the
// first range port. Proto is deliberately NOT part of the key: a proto change
// keeps the same guest port and must REPLACE the entry, not duplicate it.
func portForwardIdentity(forward domain.PortForwardShape) string {
	return portForwardViewIdentity(domain.PortForwardView{
		GuestIPMustBeZero: nil,
		GuestIP:           "",
		GuestPort:         forward.GuestPort,
		GuestPortRange:    forward.GuestPortRange,
		GuestSocket:       forward.GuestSocket,
		HostIP:            "",
		HostPort:          nil,
		HostPortRange:     nil,
		HostSocket:        "",
		Proto:             "",
		Reverse:           false,
		Ignore:            false,
		Static:            false,
	})
}

func portForwardViewIdentity(view domain.PortForwardView) string {
	if view.GuestSocket != "" {
		return "socket:" + view.GuestSocket
	}

	if view.GuestPort != nil {
		return "port:" + strconv.Itoa(*view.GuestPort)
	}

	if len(view.GuestPortRange) > 0 {
		return "range:" + strconv.Itoa(view.GuestPortRange[0])
	}

	return ""
}

func diskIdentity(disk domain.AdditionalDisk) string {
	return disk.Name
}

// toMountShape converts a live view back to a declared shape: MountView and
// MountShape have identical fields (different tags); the conversion copies
// every field across.
func toMountShape(view domain.MountView) domain.MountShape {
	return domain.MountShape(view)
}

// toPortForwardShape converts a live view back to a declared shape:
// PortForwardView and PortForwardShape have identical fields (different
// tags); the conversion copies every field across.
func toPortForwardShape(view domain.PortForwardView) domain.PortForwardShape {
	return domain.PortForwardShape(view)
}

// toAdditionalDisk is the identity conversion for additional disks: declared
// and live share the same type.
func toAdditionalDisk(disk domain.AdditionalDisk) domain.AdditionalDisk {
	return disk
}
