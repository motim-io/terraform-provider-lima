package lima

import (
	"os"
	"path/filepath"
	"time"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// Lima version constraints.
const (
	// DefaultLimactlBinary is the default Lima binary name.
	defaultLimactlBinary = "limactl"

	// DefaultSSHBinary is the default ssh binary name.
	defaultSSHBinary = "ssh"

	// minLimactlVersion is the minimum supported Lima version, owned by
	// domain.MinLimactlVersion so user-facing messages render the same floor.
	minLimactlVersion = domain.MinLimactlVersion

	// MaxTestedLimactlVersion is the maximum tested Lima version.
	maxTestedLimactlVersion = "2.3.1"
)

// SSH transport constants.
const (
	// sshTransportExitCode is the ssh exit code reserved for ssh-level
	// failures (connection, authentication, host-key problems).
	sshTransportExitCode = 255
)

// Binary resolution constants.
const (
	// miseDispatcherName is the name of the multi-call dispatcher mise
	// installs shims for: a shim is a symlink to the mise binary, which
	// dispatches to the requested CLI by argv[0].
	miseDispatcherName = "mise"

	// maxSymlinkHops bounds iterative symlink resolution so a symlink cycle
	// cannot spin forever.
	maxSymlinkHops = 255
)

// defaultLimaHome is Lima's default home directory, resolved from ~/.lima.
// Evaluated lazily so it reflects the HOME environment at call time. It
// resolves via os.UserHomeDir — the same source helpers.ResolveHome uses —
// so both degrade identically when HOME is unset: UserHomeDir fails and
// this returns "", which the service leaves unset and Lima surfaces as its
// own home-directory error.
func defaultLimaHome() string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	return filepath.Join(homeDir, ".lima")
}

// Lima subprocess defaults.
const (
	// LimactlWaitDelay is the timeout for cmd.Wait() to handle orphaned subprocess pipes.
	limactlWaitDelay = 30 * time.Second
)

// Service behavior defaults.
const (
	// DefaultServiceTimeout is the default timeout for service operations.
	defaultServiceTimeout = 20 * time.Minute

	// DefaultStartInstanceTimeout is the default timeout for StartInstance
	// operations. Aligned with Lima's own start timeout
	// (instance.DefaultWatchHostAgentEventsTimeout, 10 minutes), which
	// limactl receives via --timeout and handles gracefully.
	defaultStartInstanceTimeout = 10 * time.Minute

	// startTimeoutGraceDivisor extends the hard context deadline of
	// StartInstance beyond the --timeout handed to limactl by 10%
	// (StartTimeout + StartTimeout/startTimeoutGraceDivisor): limactl's own
	// graceful timeout handling fires first (its watch starts seconds after
	// launch), and the context remains a safety net for a hung limactl.
	startTimeoutGraceDivisor = 10

	// DefaultPollTimeout is the default polling timeout.
	defaultPollTimeout = 2 * time.Minute

	// DefaultPollMaxRetries is the default number of polling retries.
	defaultPollMaxRetries = 120

	// DefaultPollInitialDelay is the default initial polling delay.
	defaultPollInitialDelay = 1 * time.Second

	// DefaultPollMaxDelay is the maximum polling delay.
	defaultPollMaxDelay = 5 * time.Second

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

// Lima instance status values, owned by domain (single source of truth for
// the wire vocabulary).
const (
	// statusRunning is the instance status Lima reports while the VM is up.
	statusRunning = domain.StatusRunning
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

	// DefaultSubCommandValidate is the Limactl subcommand for validating an
	// instance config (template validate: full limayaml load + validate).
	defaultSubCommandValidate = "validate"

	// defaultAutostartCondition is Lima's default `autostart enable
	// --condition` value ("login": start on user session).
	defaultAutostartCondition = "login"
)

// ValidateInstance temp-file constants. Lima reads a config from a file path
// (deriving the instance name from the file name), so validation writes the
// resolved YAML to a private temp file. The file mode keeps the config — which
// may embed provisioning scripts — unreadable to other users.
const (
	// validateTempDirPattern is the os.MkdirTemp pattern for the private dir.
	validateTempDirPattern = "terraform-provider-lima-validate-*"

	// validateTempFileName is the config file name inside the private dir.
	validateTempFileName = "config.yaml"

	// validateTempFilePerm is the config file mode (owner read/write only).
	validateTempFilePerm = 0o600
)

// Argument parsing constants.
const (
	// SensitiveArgSplitN is the number of parts to return from SplitN when masking
	// a sensitive key=value argument.
	sensitiveArgSplitN = 2
)
