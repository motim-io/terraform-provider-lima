package lima

import (
	"os"
	"path/filepath"
	"time"
)

// Lima version constraints.
const (
	// DefaultLimactlBinary is the default Lima binary name.
	defaultLimactlBinary = "limactl"

	// MinLimactlVersion is the minimum supported Lima version.
	minLimactlVersion = "2.2.1"

	// MaxTestedLimactlVersion is the maximum tested Lima version.
	maxTestedLimactlVersion = "2.3.0"
)

// Lima home directory defaults.
var (
	// DefaultLimaHome is Lima's default home directory, resolved from ~/.lima.
	defaultLimaHome = filepath.Join(os.Getenv("HOME"), ".lima")
)

// Lima subprocess defaults.
const (
	// LimactlWaitDelay is the timeout for cmd.Wait() to handle orphaned subprocess pipes.
	limactlWaitDelay = 30 * time.Second

	// DefaultSSHSockSuffix is the fixed prefix of Lima's SSH socket path.
	defaultSSHSockSuffix = "/ssh.sock."

	// DefaultSSHSockRandomLen is the length of the random suffix appended to
	// Lima's SSH socket path (e.g. ssh.sock.1a2b3c4d5e6f7g8h).
	defaultSSHSockRandomLen = 16
)

// Service behavior defaults.
const (
	// DefaultServiceTimeout is the default timeout for service operations.
	defaultServiceTimeout = 20 * time.Minute

	// DefaultStartInstanceTimeout is the default timeout for StartInstance operations.
	defaultStartInstanceTimeout = 5 * time.Minute

	// DefaultPollTimeout is the default polling timeout.
	defaultPollTimeout = 2 * time.Minute

	// DefaultPollMaxRetries is the default number of polling retries.
	defaultPollMaxRetries = 120

	// DefaultPollInitialDelay is the default initial polling delay.
	defaultPollInitialDelay = 1 * time.Second

	// DefaultPollMaxDelay is the maximum polling delay.
	defaultPollMaxDelay = 5 * time.Second

	// DefaultMaxPollOptions is the maximum number of poll options the Service can set.
	defaultMaxPollOptions = 3

	// DefaultSharedSetupKey is the home-wide lock key for SSH keypair setup.
	defaultSharedSetupKey = "_home"
)

// Status values used by polling operations.
const (
	// StatusAbsent indicates a resource does not exist.
	statusAbsent = "absent"

	// StatusPresent indicates a resource exists.
	statusPresent = "present"
)

// YAML rendering defaults.
const (
	// DefaultYAMLIndent is the default indentation for YAML output.
	defaultYAMLIndent = 2
)

// Limactl command flags and constants.
const (
	// DefaultTtyFalseFlag disables TTY in Limactl commands to prevent stderr pollution.
	defaultTtyFalseFlag = "--tty=false"

	// DefaultSubCommandCreate is the Limactl subcommand for creating new resources.
	defaultSubCommandCreate = "create"

	// DefaultSubCommandClone is the Limactl subcommand for cloning instances.
	defaultSubCommandClone = "clone"
)

// System limits.
const (
	// DefaultUnixPathMax is the macOS limit for Unix socket paths.
	defaultUnixPathMax = 104
)

// Argument parsing constants.
const (
	// SensitiveArgSplitN is the number of parts to return from SplitN when masking
	// a sensitive key=value argument.
	sensitiveArgSplitN = 2
)

// commandError output limits.
const (
	// MaxCommandErrorDetailsLines is the maximum number of sanitized stderr
	// lines returned by commandError.Details.
	maxCommandErrorDetailsLines = 20
)

// TemplateMatch enum values.
const (
	// TemplateUnknown means the verification could not determine anything.
	TemplateUnknown TemplateMatch = iota

	// TemplateConsistent means the instance uses at least one image from the template.
	TemplateConsistent

	// TemplateMismatch means the instance uses none of the template's images.
	TemplateMismatch
)
