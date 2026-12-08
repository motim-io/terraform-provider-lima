package provider

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// List-edit helpers: identity matching, template-entry preservation, and the
// no-op guard shared by the in-place edit path (Update) and the drift
// reconciliation (Read). The live config Lima reports is DEFAULTED and
// template-merged, so every comparison works on DECLARED fields only — Lima's
// defaults must never leak into Terraform state.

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

// preservedMounts returns the live entries whose identity matches none of the
// previously declared mounts — the contributions Lima's template machinery
// made (e.g. the base template's "~" mount) that `--set`, which replaces the
// whole list and does not re-run template merging, must carry across.
func preservedMounts(live []domain.MountView, previous []domain.MountShape) []domain.MountView {
	known := make(map[string]struct{}, len(previous))

	for _, mount := range previous {
		known[mountIdentity(mount)] = struct{}{}
	}

	var out []domain.MountView

	for _, view := range live {
		if _, declared := known[mountViewIdentity(view)]; !declared {
			out = append(out, view)
		}
	}

	return out
}

func preservedPortForwards(live []domain.PortForwardView,
	previous []domain.PortForwardShape,
) []domain.PortForwardView {
	known := make(map[string]struct{}, len(previous))

	for _, forward := range previous {
		known[portForwardIdentity(forward)] = struct{}{}
	}

	var out []domain.PortForwardView

	for _, view := range live {
		if _, declared := known[portForwardViewIdentity(view)]; !declared {
			out = append(out, view)
		}
	}

	return out
}

func preservedDisks(live []domain.AdditionalDisk, previous []domain.AdditionalDisk) []domain.AdditionalDisk {
	known := make(map[string]struct{}, len(previous))

	for _, disk := range previous {
		known[diskIdentity(disk)] = struct{}{}
	}

	var out []domain.AdditionalDisk

	for _, disk := range live {
		if _, declared := known[diskIdentity(disk)]; !declared {
			out = append(out, disk)
		}
	}

	return out
}

// mergeMountsForEdit builds the full list to --set: newly declared entries
// first (matching `limactl create` order), then the preserved template
// contributions converted back to declared shapes. Lima re-defaults the
// carried entries on load, so copying the live values as-is is safe. An
// identity the user now declares must not also survive as an inherited entry,
// or it would be mounted twice.
func mergeMountsForEdit(declared []domain.MountShape, preserved []domain.MountView) []domain.MountShape {
	known := make(map[string]struct{}, len(declared))

	for _, mount := range declared {
		known[mountIdentity(mount)] = struct{}{}
	}

	out := make([]domain.MountShape, 0, len(declared)+len(preserved))
	out = append(out, declared...)

	for _, view := range preserved {
		if _, declared := known[mountViewIdentity(view)]; declared {
			continue
		}

		// MountView and MountShape have identical fields (different tags);
		// the conversion copies every field across.
		out = append(out, domain.MountShape(view))
	}

	return out
}

func mergePortForwardsForEdit(declared []domain.PortForwardShape,
	preserved []domain.PortForwardView,
) []domain.PortForwardShape {
	known := make(map[string]struct{}, len(declared))

	for _, forward := range declared {
		known[portForwardIdentity(forward)] = struct{}{}
	}

	out := make([]domain.PortForwardShape, 0, len(declared)+len(preserved))
	out = append(out, declared...)

	for _, view := range preserved {
		if _, declared := known[portForwardViewIdentity(view)]; declared {
			continue
		}

		// PortForwardView and PortForwardShape have identical fields
		// (different tags); the conversion copies every field across.
		out = append(out, domain.PortForwardShape(view))
	}

	return out
}

func mergeDisksForEdit(declared []domain.AdditionalDisk, preserved []domain.AdditionalDisk) []domain.AdditionalDisk {
	known := make(map[string]struct{}, len(declared))

	for _, disk := range declared {
		known[diskIdentity(disk)] = struct{}{}
	}

	out := make([]domain.AdditionalDisk, 0, len(declared)+len(preserved))
	out = append(out, declared...)

	for _, disk := range preserved {
		if _, declared := known[diskIdentity(disk)]; declared {
			continue
		}

		out = append(out, disk)
	}

	return out
}

// mountMatchesLive reports whether the live entry already reflects every
// DECLARED field of the declared entry. Declared-nil pointers, empty strings
// and nil slices are not declared and never compared. Nested option blocks
// declared nil stay nil; a declared block against a nil live block keeps the
// declared value (Lima may default it away or nil it in plain mode).
func mountMatchesLive(live domain.MountView, declared domain.MountShape) bool {
	if !stringPtrMatches(live.MountPoint, declared.MountPoint) {
		return false
	}

	if !boolPtrMatches(live.Writable, declared.Writable) {
		return false
	}

	return sshfsMatches(live.SSHFS, declared.SSHFS) &&
		ninePMatches(live.NineP, declared.NineP) &&
		virtiofsMatches(live.Virtiofs, declared.Virtiofs)
}

func sshfsMatches(live *domain.SSHFSShape, declared *domain.SSHFSShape) bool {
	if declared == nil || live == nil {
		return true
	}

	return boolPtrMatches(live.Cache, declared.Cache) &&
		boolPtrMatches(live.FollowSymlinks, declared.FollowSymlinks) &&
		stringPtrMatches(live.SFTPDriver, declared.SFTPDriver)
}

func ninePMatches(live *domain.NinePShape, declared *domain.NinePShape) bool {
	if declared == nil || live == nil {
		return true
	}

	return stringPtrMatches(live.SecurityModel, declared.SecurityModel) &&
		stringPtrMatches(live.ProtocolVersion, declared.ProtocolVersion) &&
		stringPtrMatches(live.Msize, declared.Msize) &&
		stringPtrMatches(live.Cache, declared.Cache)
}

func virtiofsMatches(live *domain.VirtiofsShape, declared *domain.VirtiofsShape) bool {
	if declared == nil || live == nil {
		return true
	}

	if declared.QueueSize != nil && (live.QueueSize == nil || *declared.QueueSize != *live.QueueSize) {
		return false
	}

	return true
}

// stringPtrMatches reports whether a declared pointer string is either not
// declared (nil) or equal to the live value.
func stringPtrMatches(live *string, declared *string) bool {
	if declared == nil {
		return true
	}

	return live != nil && *live == *declared
}

func boolPtrMatches(live *bool, declared *bool) bool {
	if declared == nil {
		return true
	}

	return live != nil && *live == *declared
}

// stringDrifted reports whether a declared plain string is set and differs
// from the live value. Empty declared strings are not declared.
func stringDrifted(declared, live string) bool {
	return declared != "" && declared != live
}

// portForwardMatchesLive compares declared single ports and flags only: Lima
// expands port ranges into individual entries, so declared ranges are never
// compared.
func portForwardMatchesLive(live domain.PortForwardView, declared domain.PortForwardShape) bool {
	return pfGuestMatches(live, declared) && pfHostMatches(live, declared) && pfFlagsMatches(live, declared)
}

func pfGuestMatches(live domain.PortForwardView, declared domain.PortForwardShape) bool {
	if !boolPtrMatches(live.GuestIPMustBeZero, declared.GuestIPMustBeZero) {
		return false
	}

	if stringDrifted(declared.GuestIP, live.GuestIP) {
		return false
	}

	if declared.GuestPort != nil && (live.GuestPort == nil || *declared.GuestPort != *live.GuestPort) {
		return false
	}

	if stringDrifted(declared.GuestSocket, live.GuestSocket) {
		return false
	}

	return true
}

func pfHostMatches(live domain.PortForwardView, declared domain.PortForwardShape) bool {
	if stringDrifted(declared.HostIP, live.HostIP) {
		return false
	}

	if declared.HostPort != nil && (live.HostPort == nil || *declared.HostPort != *live.HostPort) {
		return false
	}

	if stringDrifted(declared.HostSocket, live.HostSocket) {
		return false
	}

	return true
}

func pfFlagsMatches(live domain.PortForwardView, declared domain.PortForwardShape) bool {
	if stringDrifted(declared.Proto, live.Proto) {
		return false
	}

	if declared.Reverse && !live.Reverse {
		return false
	}

	if declared.Ignore && !live.Ignore {
		return false
	}

	if declared.Static && !live.Static {
		return false
	}

	return true
}

func diskMatchesLive(live domain.AdditionalDisk, declared domain.AdditionalDisk) bool {
	if !boolPtrMatches(live.Format, declared.Format) {
		return false
	}

	if !stringPtrMatches(live.FSType, declared.FSType) {
		return false
	}

	if !boolPtrMatches(live.Mount, declared.Mount) {
		return false
	}

	if !stringPtrMatches(live.MountPoint, declared.MountPoint) {
		return false
	}

	if len(declared.FSArgs) > 0 && !slices.Equal(declared.FSArgs, live.FSArgs) {
		return false
	}

	return true
}

// mountsEditIsNoOp reports whether every entry of final already exists in
// live under the same identity with matching declared fields, and the counts
// are equal: an extra live entry would be dropped by --set, which is a real
// change, not a no-op.
func mountsEditIsNoOp(final []domain.MountShape, live []domain.MountView) bool {
	if len(final) != len(live) {
		return false
	}

	for _, mount := range final {
		if !findMatchingMount(live, mount) {
			return false
		}
	}

	return true
}

func findMatchingMount(live []domain.MountView, mount domain.MountShape) bool {
	identity := mountIdentity(mount)

	for _, view := range live {
		if mountViewIdentity(view) == identity && mountMatchesLive(view, mount) {
			return true
		}
	}

	return false
}

func portForwardsEditIsNoOp(final []domain.PortForwardShape, live []domain.PortForwardView) bool {
	if len(final) != len(live) {
		return false
	}

	for _, forward := range final {
		if !findMatchingPortForward(live, forward) {
			return false
		}
	}

	return true
}

func findMatchingPortForward(live []domain.PortForwardView, forward domain.PortForwardShape) bool {
	identity := portForwardIdentity(forward)

	for _, view := range live {
		if portForwardViewIdentity(view) == identity && portForwardMatchesLive(view, forward) {
			return true
		}
	}

	return false
}

func disksEditIsNoOp(final []domain.AdditionalDisk, live []domain.AdditionalDisk) bool {
	if len(final) != len(live) {
		return false
	}

	for _, disk := range final {
		if !findMatchingDisk(live, disk) {
			return false
		}
	}

	return true
}

func findMatchingDisk(live []domain.AdditionalDisk, disk domain.AdditionalDisk) bool {
	identity := diskIdentity(disk)

	for _, candidate := range live {
		if diskIdentity(candidate) == identity && diskMatchesLive(candidate, disk) {
			return true
		}
	}

	return false
}
