package provider

import "errors"

// Sentinel errors returned by the provider. Wrapped with context at the call
// site so callers can match on errors.Is.
var (
	errMissingLimaHome = errors.New(
		"lima_home is not set and HOME is not set: provide lima_home in the provider configuration",
	)
	errNoInstanceSource       = errors.New("one of template, config, or images is required")
	errTemplateImagesConflict = errors.New("images cannot be combined with a template; use template or images, not both")
	errNotImageObject         = errors.New("expected an image object")
	errUnknownImageObject     = errors.New("unknown image object")
	errMissingImageLocation   = errors.New("image location is required")
	errMissingResourceName    = errors.New("a name is required")
	errMissingDiskSize        = errors.New("a disk size is required (e.g. `20GiB`)")
)
