package domain

import "errors"

// Sentinel errors returned by the Lima resource operations. Consumers match
// them with errors.Is.
var (
	// ErrInstanceNotFound is returned when a Lima instance is not found.
	ErrInstanceNotFound = errors.New("lima instance not found")
	// ErrInstanceProtected is returned when trying to delete a protected instance.
	ErrInstanceProtected = errors.New("instance is protected")
	// ErrPostCreateFailure is returned when an instance was created but a
	// post-create step (protection or autostart) failed. Consumers match it
	// with errors.Is to recover partial state; the underlying cause stays
	// inspectable through dual-%w wrapping.
	ErrPostCreateFailure = errors.New("lima instance created but a post-create step failed")

	// ErrDiskNotFound is returned when a disk is not found.
	ErrDiskNotFound = errors.New("lima disk not found")
	// ErrDiskExists is returned when a disk with the given name already exists.
	ErrDiskExists = errors.New("lima disk already exists")
	// ErrDiskShrink is returned when trying to shrink a disk.
	ErrDiskShrink = errors.New("lima disk shrinking is not supported")
	// ErrDiskInUse is returned when trying to delete a disk that is currently in use.
	ErrDiskInUse = errors.New("disk is in use")

	// ErrNetworkNotFound is returned when a Lima network is not found.
	ErrNetworkNotFound = errors.New("lima network not found")
	// ErrNetworkReserved is returned when a network name conflicts with a Lima default network.
	ErrNetworkReserved = errors.New("network name conflicts with a Lima default network")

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
