package provider

import (
	"errors"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// Sentinel errors returned by the provider. Wrapped with context at the call
// site so callers can match on errors.Is.
var (
	errNoInstanceSource       = errors.New("one of template, config, images, or clone_from is required")
	errTemplateImagesConflict = errors.New("images cannot be combined with a template; " +
		"use template or images, not both")
	errCloneFromConflict = errors.New("clone_from cannot be combined with template, config, or images; " +
		"use clone_from OR template/config/images, not both")
	errNotImageObject              = errors.New("expected an image object")
	errUnknownImageObject          = errors.New("unknown image object")
	errMissingImageLocation        = errors.New("image location is required")
	errMissingResourceName         = errors.New("a name is required")
	errMissingSnapshotInstance     = errors.New("instance is required")
	errMissingSnapshotTag          = errors.New("tag is required")
	errMissingDiskSize             = errors.New("a disk size is required (e.g. `20GiB`)")
	errMissingDiskSizeUnlessSource = errors.New("a disk size is required (e.g. `20GiB`) unless `source` is set")
	errNonPositiveDiskSize         = errors.New("disk size must be positive")
	errDiskSourceWithSize          = errors.New("size cannot be combined with source; " +
		"an imported disk takes its size from the source file")
	errDiskSourceWithFormat = errors.New("format cannot be combined with source; " +
		"an imported disk takes its format from the source file")
	errMissingKernelLocation        = errors.New("kernel location is required")
	errMissingInitrdLocation        = errors.New("initrd location is required")
	errMissingAdditionalDisk        = errors.New("additional_disks entries must be objects")
	errMissingAdditionalDiskName    = errors.New("additional_disks entries require a name")
	errMissingMount                 = errors.New("mounts entries must be objects")
	errMissingMountLocation         = errors.New("mounts entries require a location")
	errMissingFirmwareImage         = errors.New("firmware.images entries must be objects")
	errMissingFirmwareImageLocation = errors.New("firmware.images entries require a location")
	errMissingProvision             = errors.New("provision entries must be objects")
	errMissingProbe                 = errors.New("probes entries must be objects")
	errMissingPortForward           = errors.New("port_forwards entries must be objects")
	errMissingCopyToHost            = errors.New("copy_to_host entries must be objects")
	errMissingNetwork               = errors.New("networks entries must be objects")
	errMissingFileImage             = errors.New("image entries must be objects")
	errMissingFileImageLocation     = errors.New("image entries require a location")
	errInvalidPortForwardRange      = errors.New("port_forwards ranges must contain exactly 2 elements")
	errInvalidFirmwareObject        = errors.New("firmware must not be a null object; absence is handled by the caller")
	errInvalidContainerdObject      = errors.New("containerd must not be a null object; absence is handled by the caller")
	errInvalidOsOptsObject          = errors.New("os_opts must not be a null object; absence is handled by the caller")
	errInvalidResourceID            = errors.New("invalid resource ID")
	errInvalidSnapshotImport        = errors.New("invalid snapshot import ID")
	errNegativeValue                = errors.New("must not be negative")
	errInvalidNamePrefix            = errors.New("must not contain '/', ':', or whitespace")
)

// Exported sentinels for provider configuration validation and per-host
// service resolution. Matched with errors.Is by callers outside the package.
var (
	ErrReservedHostName = errors.New("reserved host name")
	ErrInvalidHostName  = errors.New("invalid host configuration")
	ErrUnknownHost      = errors.New("unknown host")
)

// serviceError renders a service error for a diagnostic: SSH transport
// failures, missing remote limactl, and broken instances get dedicated
// summaries with actionable remedies; everything else falls through to
// serviceErrorHint. Unmatched errors keep the caller's summary and the raw
// error text.
func serviceError(err error, summary string) (string, string) {
	switch {
	case errors.Is(err, domain.ErrSSHTransport):
		return "SSH Transport Error", err.Error() +
			". Check the host's SSH connectivity and configuration " +
			"(reachability, key-based auth, host keys); the provider " +
			"could not run limactl over SSH on the host"
	case errors.Is(err, domain.ErrRemoteLimactlNotFound):
		return "Remote limactl Not Found", err.Error() +
			". Install limactl on the remote host (>= " + domain.MinLimactlVersion +
			") or set limactl_path for the host"
	case errors.Is(err, domain.ErrInstanceBroken):
		return "Instance Broken", err.Error() +
			". The Lima VM failed to come up, so the instance is registered but unusable; " +
			"polling was aborted instead of waiting for it to settle. Inspect it with " +
			"'limactl list' and 'limactl logs', or destroy and recreate it"
	default:
		return serviceErrorHint(err, summary)
	}
}

// serviceErrorHint renders the dedicated diagnostics for the error-hints
// sentinel families: disks held by another instance, resources that already
// exist on the host, refused disk shrinks, and protected instances. Each
// detail keeps the original error text (which names the holder / colliding
// resource) and appends the remedy. Unmatched errors keep the caller's
// summary and the raw error text.
func serviceErrorHint(err error, summary string) (string, string) {
	switch {
	case errors.Is(err, domain.ErrDiskInUse):
		return "Disk In Use", err.Error() +
			". The disk is held by another instance: stop the holding instance " +
			"first (or remove the disk from its additional_disks), then retry"
	case errors.Is(err, domain.ErrDiskExists):
		return "Disk Already Exists", err.Error() +
			". The disk exists on the host but is not managed in this state — " +
			"import it: terraform import lima_disk <host>/<name>"
	case errors.Is(err, domain.ErrInstanceExists):
		return "Instance Already Exists", err.Error() +
			". The instance exists on the host but is not managed in this state — " +
			"import it: terraform import lima_instance <host>/<name>"
	case errors.Is(err, domain.ErrNetworkExists):
		return "Network Already Exists", err.Error() +
			". The network exists on the host but is not managed in this state — " +
			"import it: terraform import lima_network <host>/<name>"
	case errors.Is(err, domain.ErrDiskShrink):
		return "Disk Shrink Refused", err.Error() +
			". Lima disks are grow-only: recreate the resource with the " +
			"smaller size to shrink it"
	case errors.Is(err, domain.ErrInstanceProtected):
		return "Instance Protected", err.Error() +
			". The instance is protected from deletion: unprotect it first, " +
			"then retry"
	default:
		return summary, err.Error()
	}
}
