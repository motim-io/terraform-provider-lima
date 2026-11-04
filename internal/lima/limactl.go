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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hashicorp/go-version"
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

// errUnsupportedLimactlVersion is the static sentinel for version mismatch.
var errUnsupportedLimactlVersion = errors.New("unsupported Limactl version")

// UnsupportedLimactlVersionError returns a version mismatch error.
func UnsupportedLimactlVersionError(installed, minimum string) error {
	return fmt.Errorf("%w: %q (need at least %q)", errUnsupportedLimactlVersion, installed, minimum)
}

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
		return "", UnsupportedLimactlVersionError(installedVersion.String(), MinLimactlVersion)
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
		return nil, fmt.Errorf("%w: %s", ErrParseVersion, fields[2])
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

// MaxLines is the maximum number of stderr lines to include in error details.
const MaxLines = 20

// Lima logrus stderr format:
//
//	time="2026-07-27T07:54:14+02:00" level=error msg="Download failed"
//
// The msg value is a Go-quoted string, so escaped quotes and newlines inside
// it must survive extraction intact.
var logrusLine = regexp.MustCompile(`^time="[^"]*"\s+level=(\w+)\s+msg=(.*)$`)

// LogLine is one parsed line of Lima's stderr output.
type LogLine struct {
	Level   string
	Message string
}

func (l LogLine) String() string {
	if l.Level == "" || l.Level == "info" {
		return l.Message
	}

	return l.Level + ": " + l.Message
}

// sanitizeStderrLines parses Lima stderr into structured lines, dropping
// progress noise and decoding quoted messages. Lines that do not match Lima's
// log format are passed through verbatim.
func sanitizeStderrLines(stderr string) []LogLine {
	var out []LogLine

	for raw := range strings.SplitSeq(stderr, "\n") {
		line := strings.TrimRight(raw, "\r \t")
		if line == "" {
			continue
		}

		match := logrusLine.FindStringSubmatch(line)
		if match == nil {
			// Progress bars and carriage-return redraws are not useful.
			if strings.Contains(raw, "\r") || isProgressNoise(line) {
				continue
			}

			out = append(out, LogLine{Level: "", Message: line})

			continue
		}

		level := match[1]
		msg := unquoteMessage(match[2])

		if level == "debug" || level == "trace" {
			continue
		}

		out = append(out, LogLine{Level: level, Message: msg})
	}

	return out
}

// unquoteMessage decodes the Go-quoted msg= value. Lima escapes embedded
// quotes, backticks are left as-is, and \n becomes a real newline.
func unquoteMessage(raw string) string {
	input := strings.TrimSpace(raw)
	if len(input) < 2 || input[0] != '"' {
		return input
	}

	decoded, decodeErr := strconv.Unquote(input)
	if decodeErr == nil {
		// Unquote keeps a carriage return; the manual scan below drops it.
		return strings.ReplaceAll(decoded, "\r", "")
	}

	return decodeFallback(input)
}

// decodeFallback manually decodes a Go-quoted string up to the closing quote.
// Used when strconv.Unquote fails (e.g., truncated log lines).
func decodeFallback(input string) string {
	var builder strings.Builder

	for idx := 1; idx < len(input); idx++ {
		char := input[idx]
		if char == '"' {
			break
		}

		if char == '\\' && idx+1 < len(input) {
			idx++

			switch input[idx] {
			case 'n':
				builder.WriteByte('\n')
			case 't':
				builder.WriteByte('\t')
			case 'r':
				// drop
			default:
				builder.WriteByte(input[idx])
			}

			continue
		}

		builder.WriteByte(char)
	}

	return builder.String()
}

func isProgressNoise(line string) bool {
	// e.g. "1.23 GiB / 4.00 GiB [====>-----] 30.00%"
	return strings.Contains(line, "] ") && strings.Contains(line, "%") &&
		strings.Contains(line, "[")
}

// CommandError describes a failed limactl invocation. It carries enough
// context to build an actionable diagnostic without leaking secrets: Args are
// redacted at construction time and Stderr is sanitised of Lima's logrus
// decoration.
type CommandError struct {
	Binary   string
	Args     []string
	ExitCode int
	Stdout   string
	Stderr   string
	Cause    error
}

func (e *CommandError) Error() string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "%s %s", e.Binary, strings.Join(e.Args, " "))

	if e.ExitCode != 0 {
		fmt.Fprintf(&builder, ": exit status %d", e.ExitCode)
	}

	if msg := e.Message(); msg != "" {
		fmt.Fprintf(&builder, ": %s", msg)
	}

	if e.Cause != nil && e.ExitCode == 0 {
		fmt.Fprintf(&builder, ": %v", e.Cause)
	}

	return builder.String()
}

// Message returns the most useful single line Lima produced, with logrus
// timestamps and level prefixes removed. Lima writes its fatal reason last, so
// the final fatal/error line is preferred when present.
func (e *CommandError) Message() string {
	lines := sanitizeStderrLines(e.Stderr)
	if len(lines) == 0 {
		return ""
	}

	for _, line := range slices.Backward(lines) {
		if line.Level == "fatal" || line.Level == "error" {
			return line.Message
		}
	}

	return lines[len(lines)-1].Message
}

// Details returns sanitised stderr suitable for embedding in a diagnostic,
// capped so a runaway log cannot dominate the output.
func (e *CommandError) Details() string {
	lines := sanitizeStderrLines(e.Stderr)

	if len(lines) > MaxLines {
		lines = lines[len(lines)-MaxLines:]
	}

	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.String())
	}

	return strings.Join(out, "\n")
}

// Unwrap implements the error interface for CommandError.
func (e *CommandError) Unwrap() error { return e.Cause }

// hasCommandErrorReason extracts the reason from a CommandError and checks
// whether it contains the given substring (case-insensitive).
func hasCommandErrorReason(err error, reason string) bool {
	var cmdErr *CommandError
	if !errors.As(err, &cmdErr) {
		return false
	}

	msg := strings.ToLower(cmdErr.Message())

	return strings.Contains(msg, reason)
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
