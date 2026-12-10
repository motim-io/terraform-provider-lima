package domain

import "errors"

// Sentinel errors returned by the Lima resource operations. Consumers match
// them with errors.Is.
var (
	// ErrInstanceNotFound is returned when a Lima instance is not found.
	ErrInstanceNotFound = errors.New("lima instance not found")
	// ErrInstanceExists is returned when an instance with the given name
	// already exists. The controller wraps the limactl collision error with it.
	ErrInstanceExists = errors.New("lima instance already exists")
	// ErrInstanceProtected is returned when trying to delete a protected instance.
	ErrInstanceProtected = errors.New("instance is protected")
	// ErrInstanceBroken is returned when an instance is in the broken state:
	// Lima registered it but the VM failed to come up, so it is unusable and
	// waiting for it to settle would spin forever. Consumers match it with
	// errors.Is to abort polling and surface a dedicated diagnostic.
	ErrInstanceBroken = errors.New("lima instance is in the broken state")
	// ErrPostCreateFailure is returned when an instance was created but a
	// post-create step (protection or autostart) failed. Consumers match it
	// with errors.Is to recover partial state; the underlying cause stays
	// inspectable through dual-%w wrapping.
	ErrPostCreateFailure = errors.New("lima instance created but a post-create step failed")

	// ErrDiskNotFound is returned when a disk is not found.
	ErrDiskNotFound = errors.New("lima disk not found")
	// ErrDiskExists is returned when a disk with the given name already
	// exists. The controller wraps the limactl collision error with it.
	ErrDiskExists = errors.New("lima disk already exists")
	// ErrDiskShrink is returned when trying to shrink a disk. The controller
	// wraps the limactl shrink refusal with it.
	ErrDiskShrink = errors.New("lima disk shrinking is not supported")
	// ErrDiskInUse is returned when Lima refuses because a disk is held:
	// resizing a disk used by a running instance, or starting an instance
	// whose additional disk is locked by another instance. The controller
	// wraps the limactl refusal with it.
	ErrDiskInUse = errors.New("lima disk is in use")

	// ErrNetworkNotFound is returned when a Lima network is not found.
	ErrNetworkNotFound = errors.New("lima network not found")
	// ErrNetworkExists is returned when a network with the given name already
	// exists. The controller wraps the limactl collision error with it.
	ErrNetworkExists = errors.New("lima network already exists")

	// ErrSnapshotNotFound is returned when a Lima snapshot is not found.
	ErrSnapshotNotFound = errors.New("lima snapshot not found")
	// ErrSnapshotTagAmbiguous is returned when multiple snapshots share a tag
	// and none reports a creation time, so one cannot be selected.
	ErrSnapshotTagAmbiguous = errors.New("lima snapshot tag is not unique")

	// ErrSSHTransport marks transport-level failures for remote hosts: ssh
	// itself failed (exit 255 — connection, authentication, host-key problems
	// — or a known ssh-level stderr pattern) rather than the remote limactl.
	// Providers render it with a dedicated diagnostic.
	ErrSSHTransport = errors.New("ssh transport failure")
	// ErrRemoteLimactlNotFound is returned when limactl cannot be found on a
	// remote host through the probe chain.
	ErrRemoteLimactlNotFound = errors.New("limactl not found on remote host")
)
