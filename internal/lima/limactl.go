// Package lima wraps the Limactl CLI binary for managing Lima VMs, disks, and networks.
package lima

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/hashicorp/go-version"
)

var (
	// ErrUnsupportedLimactlVersion is returned when the installed limactl version is below the minimum.
	ErrUnsupportedLimactlVersion = fmt.Errorf(
		"unsupported Limactl version: must be at least %s", MinLimactlVersion)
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

const (
	// MinLimactlVersion is the minimum supported version. Versions below this are rejected.
	MinLimactlVersion = "2.2.1"
	// MaxTestedLimactlVersion is the maximum tested version. Versions above this produce a warning.
	MaxTestedLimactlVersion = "2.2.1"
	// DefaultLimactlPath is the default Limactl binary name used when no path is configured.
	DefaultLimactlPath = "limactl"

	// TtyFalseFlag disables TTY in Limactl commands to prevent stderr pollution.
	TtyFalseFlag = "--tty=false"

	// SubCommandCreate is the Limactl subcommand for creating new resources.
	SubCommandCreate = "create"

	// LimactlWaitDelay is the timeout for cmd.Wait() to handle orphaned subprocess pipes.
	LimactlWaitDelay = 30 * time.Second

	// UnixPathMax is the macOS limit for Unix socket paths (from the Lima error
	// message: "must be less than UNIX_PATH_MAX=104 characters").
	UnixPathMax = 104

	// SSHSockSuffix is the fixed portion of Lima's SSH socket path after the
	// instance directory: "/ssh.sock." followed by a 16-digit random suffix.
	// Lima reports the full path as: <LIMA_HOME>/<name>/ssh.sock.<random>.
	SSHSockSuffix = "/ssh.sock.1234567890123456"

	// DefaultLimaHome is the directory Lima uses when LIMA_HOME is unset.
	DefaultLimaHome = "~/.lima"

	// SensitiveSplitN is the number of parts to return from SplitN when masking
	// a sensitive key=value argument.
	SensitiveSplitN = 2
)

// Arch enumerates the supported CPU architectures for `limactl create --arch`.
type Arch string

// Lima CPU architectures — limactl create --help: (x86_64, aarch64, riscv64, armv7l, s390x, ppc64le).
const (
	ArchX86_64  Arch = "x86_64"
	ArchAARCH64 Arch = "aarch64"
	ArchRISCV64 Arch = "riscv64"
	ArchARMV7L  Arch = "armv7l"
	ArchS390X   Arch = "s390x"
	ArchPPC64LE Arch = "ppc64le"
)

// ContainerdMode enumerates the supported containerd modes for `limactl create --containerd`.
type ContainerdMode string

// Lima ContainerdModes — limactl create --help: (user, system, user+system, none).
const (
	ContainerdUser     ContainerdMode = "user"
	ContainerdSystem   ContainerdMode = "system"
	ContainerdUserPlus ContainerdMode = "user+system"
	ContainerdNone     ContainerdMode = "none"
)

// MountType enumerates the supported mount types for `limactl create --mount-type`.
type MountType string

// Lima mount types — limatype.MountTypes (reverse-sshfs, 9p, virtiofs, wsl2).
const (
	MountTypeReverseSSHFS MountType = "reverse-sshfs"
	MountType9P           MountType = "9p"
	MountTypeVirtioFS     MountType = "virtiofs"
	MountTypeWSL          MountType = "wsl2"
)

// NetworkMode enumerates network mode strings for `limactl create --network`.
type NetworkMode string

// Lima network mode strings — Network.Lima, Network.VZNAT (free-form, no validation).
const (
	NetworkVZNA    NetworkMode = "vzNAT"
	NetworkShared  NetworkMode = "lima:shared"
	NetworkBridged NetworkMode = "lima:bridged"
	NetworkMACVLAN NetworkMode = "lima:macvlan"
	NetworkUserV2  NetworkMode = "lima-user-v2"
	NetworkUser    NetworkMode = "user"
	NetworkSlirp   NetworkMode = "slirp4netns"
	NetworkVZ      NetworkMode = "vz"
)

// InstanceType enumerates the supported virtual machine types for `limactl create --vm-type`.
type InstanceType string

// Lima instance types — limatype.VMTypes (qemu, vz, wsl2).
const (
	InstanceTypeQEMU InstanceType = "qemu"
	InstanceTypeVZ   InstanceType = "vz"
	InstanceTypeWSL2 InstanceType = "wsl2"
)

// DiskFormat enumerates disk formats for `limactl disk create --format`.
type DiskFormat string

// Lima disk formats — limactl disk create --format: switch validates "qcow2" and "raw".
const (
	DiskFormatQcow2 DiskFormat = "qcow2"
	DiskFormatRaw   DiskFormat = "raw"
)

// NetworkCreateMode enumerates network modes for `limactl network create --mode`.
type NetworkCreateMode string

// Lima network create modes — networks.Modes (user-v2, host, shared, bridged).
const (
	NetworkModeCreateUserV2  NetworkCreateMode = "user-v2"
	NetworkModeCreateHost    NetworkCreateMode = "host"
	NetworkModeCreateShared  NetworkCreateMode = "shared"
	NetworkModeCreateBridged NetworkCreateMode = "bridged"
)

// Ctl wraps the Limactl CLI so resources never build exec calls inline.
type Ctl struct {
	Path           string
	Home           string
	Environment    map[string]string
	NamePrefix     string
	DefaultTimeout string
	Mutex          *KeyedMutex
	Router         *ConfigRouter
}

// Run executes Limactl with the given arguments and returns stdout.
func (l Ctl) Run(ctx context.Context, args ...string) (string, error) {
	path := l.Path
	if !filepath.IsAbs(path) {
		var err error

		path, err = exec.LookPath(path)
		if err != nil {
			return "", fmt.Errorf("limactl binary not found in PATH: %w", err)
		}
	}

	resolvedPath, err := VerifyBinarySafe(path)
	if err != nil {
		return "", err
	}

	var stdout, stderr bytes.Buffer

	//nolint:gosec // resolvedPath is validated by VerifyBinarySafe (symlink resolved, regular file, not world-writable)
	cmd := exec.CommandContext(ctx, resolvedPath, args...)

	var env []string
	if l.Home != "" {
		env = append(env, "LIMA_HOME="+l.Home)
	}

	env = append(env, sortedMap(l.Environment)...)

	if len(env) > 0 {
		cmd.Env = append(cmd.Env, env...)
	}

	cmd.Env = append(cmd.Env, os.Environ()...)
	cmd.Env = append(cmd.Env, "PATH="+filepath.Dir(path)+string(filepath.ListSeparator)+os.Getenv("PATH"))
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// Prevent Lima from reading from a terminal, which would hang Terraform.
	cmd.Stdin = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.WaitDelay = LimactlWaitDelay

	runErr := cmd.Run()
	if runErr != nil {
		return stdout.String(), buildCommandError(ctx, l.Path, args, stdout.String(), stderr.String(), runErr)
	}

	return stdout.String(), nil
}

// Version returns the installed Limactl version.
func (l Ctl) Version(ctx context.Context) (*version.Version, error) {
	out, err := l.Run(ctx, "--version")
	if err != nil {
		return nil, err
	}

	return ParseVersionOutput(out)
}

// CheckVersion validates the installed Limactl version against min and max tested constraints.
// Returns a warning string (empty if none) and an error (nil if version is acceptable).
func (l Ctl) CheckVersion(ctx context.Context) (string, error) {
	installedVersion, err := l.Version(ctx)
	if err != nil {
		return "", fmt.Errorf("determine Limactl version: %w", err)
	}

	minVer, err := version.NewVersion(MinLimactlVersion)
	if err != nil {
		// coverage: MinLimactlVersion is a hardcoded valid semver string ("2.2.1").
		// version.NewVersion never fails with this input — unreachable branch.
		return "", fmt.Errorf("parse minimum version %q: %w", MinLimactlVersion, err)
	}

	if installedVersion.LessThan(minVer) {
		return "", ErrUnsupportedLimactlVersion
	}

	maxVer, err := version.NewVersion(MaxTestedLimactlVersion)
	if err != nil {
		// coverage: MaxTestedLimactlVersion is a hardcoded valid semver string ("2.2.1").
		// version.NewVersion never fails with this input — unreachable branch.
		return "", fmt.Errorf("parse max tested version %q: %w", MaxTestedLimactlVersion, err)
	}

	if installedVersion.GreaterThan(maxVer) {
		warn := fmt.Sprintf(
			"Limactl version %s exceeds the maximum tested version %s; "+
				"compatibility is unverified",
			installedVersion.Original(), MaxTestedLimactlVersion)

		return warn, nil
	}

	return "", nil
}

// ParseVersionOutput parses `Limactl --version` output of the form "Limactl version 2.2.1".
func ParseVersionOutput(out string) (*version.Version, error) {
	fields := strings.Fields(strings.TrimSpace(out))
	if len(fields) < 3 || !strings.EqualFold(fields[0], "limactl") || !strings.EqualFold(fields[1], "version") {
		return nil, fmt.Errorf("%w: %q", ErrUnrecognizedVersionOutput, strings.TrimSpace(out))
	}

	v, err := version.NewVersion(fields[2])
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrParseVersion, fields[2], err)
	}

	return v, nil
}

// resolveSymlink follows a symlink and returns the absolute path of its target.
func resolveSymlink(path string) (string, error) {
	target, err := os.Readlink(path)
	if err != nil {
		// coverage: os.Readlink on a valid symlink path never fails on macOS/Linux.
		// Only reachable if the path argument itself is invalid.
		return "", fmt.Errorf("read symlink: %w", err)
	}

	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}

	resolved, err := filepath.Abs(target)
	if err != nil {
		// coverage: filepath.Abs only fails with an invalid path argument.
		// target comes from Readlink + filepath.Dir + filepath.Join — unreachable.
		return "", fmt.Errorf("resolve absolute path: %w", err)
	}

	return resolved, nil
}

// VerifyBinarySafe checks that the given binary path is safe to execute:
// the file must exist, be a regular file, and not be world-writable.
// If the path is a symlink, it resolves it and validates the target.
// Returns the resolved path on success.
func VerifyBinarySafe(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("limactl binary %q not found: %w", path, err)
	}

	if info.Mode()&os.ModeSymlink != 0 {
		// coverage: macOS ignores chmod on symlinks — permissions always 0755.
		// Only reachable on Linux where symlink permissions can differ.
		if info.Mode().Perm()&0o002 != 0 {
			return path, ErrWorldWritableBinary
		}

		resolved, err := resolveSymlink(path)
		if err != nil {
			return "", err
		}

		// coverage: TOCTOU race — symlink target deleted between Readlink and Lstat.
		// Theoretically possible but practically untestable.
		info, err = os.Lstat(resolved)
		if err != nil {
			return "", fmt.Errorf("limactl binary %q (symlink target) not found: %w", resolved, err)
		}

		path = resolved
	}

	if !info.Mode().IsRegular() || info.Mode().Perm()&0o002 != 0 {
		return path, ErrWorldWritableBinary
	}

	return path, nil
}

// buildCommandError creates a structured CommandError from a Lima command failure.
//
// If the context was cancelled/timed out, the context error is returned
// directly so callers can distinguish Lima failures from deadline exceeded.
func buildCommandError(ctx context.Context, binary string, args []string, stdout, stderr string, runErr error) error {
	// Surface context cancellation directly.
	ctxErr := ctx.Err()
	if ctxErr != nil {
		return fmt.Errorf("context error: %w", ctxErr)
	}

	exitCode := 0

	if ee, ok := errors.AsType[*exec.ExitError](runErr); ok {
		exitCode = ee.ExitCode()
	}

	return &CommandError{
		Binary:   binary,
		Args:     RedactArgs(args),
		ExitCode: exitCode,
		Stdout:   stdout,
		Stderr:   stderr,
		Cause:    runErr,
	}
}

// sensitiveKeyPatterns are never written to logs or diagnostics. Matching is on
// the uppercased key as substring, so LIMA_TOKEN and MY_API_KEY both match.
// Defined as a function to avoid global variables.
func sensitiveKeyPatterns() []string {
	return []string{
		"TOKEN", "SECRET", "PASSWORD", "PASSWD", "KEY", "CREDENTIAL", "AUTH",
	}
}

// RedactEnvValue reports whether an environment key's value must be hidden.
func RedactEnvValue(key string) bool {
	up := strings.ToUpper(key)
	for _, pattern := range sensitiveKeyPatterns() {
		if strings.Contains(up, pattern) {
			return true
		}
	}

	return false
}

// RedactArgs returns a loggable copy of an argument list.
//
// Any argument that looks like key=value with a sensitive key is masked.
func RedactArgs(args []string) []string {
	out := make([]string, len(args))
	for idx, arg := range args {
		k, _, ok := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if ok && RedactEnvValue(k) {
			out[idx] = strings.SplitN(arg, "=", SensitiveSplitN)[0] + "=(redacted)"

			continue
		}

		out[idx] = arg
	}

	return out
}

// sortedMap returns a sorted list of "key=value" strings from a map.
// This ensures deterministic environment variable ordering.
func sortedMap(entries map[string]string) []string {
	if len(entries) == 0 {
		return nil
	}

	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	result := make([]string, 0, len(keys))
	for _, k := range keys {
		result = append(result, k+"="+entries[k])
	}

	return result
}

// ValidateSocketPath checks that an instance name's SSH socket path will fit
// inside UNIX_PATH_MAX for the given LIMA_HOME.
//
// Lima only discovers this at create time and fails mid-apply; checking it up
// front turns a confusing failure into an actionable plan-time error.
//
// An empty home defaults to Lima's default (~/.lima) rather than skipping the
// check, so the common case is covered.
func ValidateSocketPath(name, home string) error {
	if home == "" {
		home = DefaultLimaHome
	}

	// Expand ~ to the real home directory if present.
	if strings.HasPrefix(home, "~") {
		expanded, err := os.UserHomeDir()
		if err == nil {
			home = filepath.Join(expanded, home[2:])
		}
	}

	// The path is: <LIMA_HOME>/<name>/ssh.sock.<random>
	// Counting characters: home + "/" + name + "/" + "ssh.sock." + 16 digits
	total := len(home) + 1 + len(name) + 1 + len("ssh.sock.") + len(SSHSockSuffix) - len("/ssh.sock.")
	if total >= UnixPathMax {
		excess := total - UnixPathMax + 1

		return fmt.Errorf("%w: instance name %q for LIMA_HOME %q: "+
			"socket path is %d characters (limit %d); shorten by %d or use shorter LIMA_HOME",
			ErrSocketPathTooLong, name, home, total, UnixPathMax, excess)
	}

	return nil
}
