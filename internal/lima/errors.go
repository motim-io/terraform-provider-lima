package lima

import "errors"

// ── Sentinel errors ─────────────────────────────────────────────────────────

// Lima resource operation errors.
var (
	// ErrInstanceNotFound is returned when a Lima instance is not found.
	ErrInstanceNotFound = errors.New("lima instance not found")
	// ErrInstanceProtected is returned when trying to delete a protected instance.
	ErrInstanceProtected = errors.New("instance is protected")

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
)

// Config render errors.
var (
	// ErrNilInput is returned when a nil value is passed to a function that requires a non-nil input.
	ErrNilInput = errors.New("nil input")
	// ErrNoTemplateClient is returned when template resolution is requested without a client.
	ErrNoTemplateClient = errors.New("template specified but no template client available")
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
	// ErrSocketPathTooLong is returned when an instance name's SSH socket path
	// exceeds macOS's UNIX_PATH_MAX limit.
	ErrSocketPathTooLong = errors.New("socket path too long for LIMA_HOME")
)

// Polling errors.
var (
	// ErrInvalidRetries is returned when MaxRetries is zero or negative.
	ErrInvalidRetries = errors.New("MaxRetries must be positive")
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
