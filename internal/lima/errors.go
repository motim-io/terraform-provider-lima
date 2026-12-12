package lima

import (
	"errors"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// ── Sentinel errors ─────────────────────────────────────────────────────────

// Config render errors.
var (
	// ErrNilInput is returned when a nil value is passed to a function that requires a non-nil input.
	ErrNilInput = errors.New("nil input")
	// ErrEmptyConfig is returned when the rendered configuration contains no meaningful settings.
	ErrEmptyConfig = errors.New("rendered an empty Lima configuration: set template, config, or at least one VM attribute")
	// ErrInstanceRequiresImages is returned when an instance config has no template and no images specified.
	ErrInstanceRequiresImages = errors.New("instance requires images: set a template or provide images in the config YAML")
	// ErrYAMLInvalid is returned when YAML cannot be parsed.
	ErrYAMLInvalid = errors.New("invalid YAML")
	// ErrYAMLNotMapping is returned when YAML is not a mapping.
	ErrYAMLNotMapping = errors.New("YAML must be a mapping (key: value pairs)")
	// ErrTemplateNotFound is returned when a template file does not exist.
	ErrTemplateNotFound = errors.New("template does not exist")
	// ErrYAMLNotConfigured is returned when the ConfigRouter is created without a YAML implementation.
	ErrYAMLNotConfigured = errors.New("config-router: YAML is required")
	// ErrControllerNotConfigured is returned when the ConfigRouter is created without a template controller.
	ErrControllerNotConfigured = errors.New("config-router: Controller is required")
)

// CLI and binary errors.
var (
	// ErrUnsupportedLimactlVersion is returned when the installed Lima version is outside the supported range.
	ErrUnsupportedLimactlVersion = errors.New("unsupported Limactl version")
	// ErrUnrecognizedVersionOutput is returned when limactl --version output cannot be parsed.
	ErrUnrecognizedVersionOutput = errors.New("unrecognized Limactl version output")
	// ErrParseVersion is returned when a version string cannot be parsed.
	ErrParseVersion = errors.New("parse Limactl version")
	// ErrWorldWritableBinary is returned when the limactl binary is world-writable.
	// This is a security check to prevent accidentally executing a modified binary.
	ErrWorldWritableBinary = errors.New("limactl binary is world-writable, refusing to execute")
	// ErrUnexpectedBinaryTarget is returned when a binary path resolves
	// through a symlink to a file whose name is neither the expected binary
	// nor the mise dispatcher: a symlink pointing at an unexpected binary is
	// rejected.
	ErrUnexpectedBinaryTarget = errors.New("unexpected resolved binary")
	// ErrSymlinkChainTooDeep is returned when a binary path's symlink chain
	// exceeds the resolution hop limit — a symlink cycle or a pathological
	// chain.
	ErrSymlinkChainTooDeep = errors.New("symlink chain too deep")
	// ErrSocketPathTooLong is returned when an instance name's SSH socket path
	// exceeds macOS's UNIX_PATH_MAX limit.
	ErrSocketPathTooLong = errors.New("socket path too long for LIMA_HOME")
)

// SSH transport errors.
var (
	// ErrSSHTargetRequired is returned when an SSHTransport is created without a target.
	ErrSSHTargetRequired = errors.New("ssh transport: target is required")
	// ErrSSHUserTargetConflict is returned when both user and a user@host
	// target are set on the same SSHTransport.
	ErrSSHUserTargetConflict = errors.New("ssh transport: conflicting user and target")
)

// Canonical transport-failure sentinels live in internal/domain so the
// provider can classify them without importing internal/lima. Aliased here so
// internal/lima's own API and tests keep matching on the same values.
var (
	// ErrSSHTransport marks transport-level failures: ssh itself failed
	// (exit 255 — connection, authentication, host-key problems — or a
	// known ssh-level stderr pattern) rather than the remote limactl.
	ErrSSHTransport = domain.ErrSSHTransport
	// ErrRemoteLimactlNotFound is returned when limactl cannot be found on
	// a remote host through the probe chain.
	ErrRemoteLimactlNotFound = domain.ErrRemoteLimactlNotFound
)

// Polling errors.
var (
	// ErrInvalidRetries is returned when MaxRetries is zero or negative.
	ErrInvalidRetries = errors.New("MaxRetries must be positive")
)

// Snapshot errors.
var (
	// ErrSnapshotUnsupported is returned when the instance's VM backend does
	// not support snapshots. The Virtualization.framework driver reports
	// "unimplemented" for every snapshot operation; QEMU with a qcow2 disk is
	// the backend that supports them.
	ErrSnapshotUnsupported = errors.New("VM backend does not support snapshots")
)

// ParseHostInfo errors.
var (
	// ErrMissingVersionField is returned when the version field is missing from limactl info output.
	ErrMissingVersionField = errors.New("parsing limactl info output: missing version field")
)

// CreateInstance errors.
var (
	// ErrCreateInstanceRequiresConfig is returned when CreateInstance is called
	// without an InstanceConfig and a configured ConfigRouter.
	ErrCreateInstanceRequiresConfig = errors.New("CreateInstance requires InstanceConfig")
)

// ResizeDisk drift-correction errors.
var (
	// ErrDiskShrinkDrift is returned when the size Lima reports after a resize
	// is smaller than the requested one: correcting the drift would shrink the
	// disk, which Lima refuses. Surfaced up front instead of a confusing
	// shrink error from the retry.
	ErrDiskShrinkDrift = errors.New("correcting the drift would shrink the disk, which Lima refuses")
	// ErrDiskDriftUnsettled is returned when the drift-correction retry
	// succeeds but Lima still reports a different size afterwards, so the
	// correction did not settle.
	ErrDiskDriftUnsettled = errors.New("drift correction did not settle")
)
