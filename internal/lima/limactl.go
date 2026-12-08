// Package lima wraps the Limactl CLI binary for managing Lima VMs, disks, and networks.
package lima

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/abi/interfaces"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// unsupportedLimactlVersionError returns a version mismatch error.
func unsupportedLimactlVersionError(installed, minimum string) error {
	return fmt.Errorf("%w: %q (need at least %q)", ErrUnsupportedLimactlVersion, installed, minimum)
}

// Controller wraps the Limactl CLI so resources never build exec calls inline.
type Controller struct {
	Path          string
	Home          string
	Environment   map[string]string
	NamePrefix    string
	VersionParser abi.VersionFactory
	WaitDelay     time.Duration
	MinVersion    interfaces.Version
	MaxVersion    interfaces.Version
	Transport     Transport
	ready         *readyState
}

// readyState guards the lazy one-time limactl version check. Held by pointer
// so value copies of Controller share it; the Controller struct itself stays
// lock-free.
type readyState struct {
	mu      sync.Mutex
	checked bool
}

// ControllerOptions holds configuration for the Controller CLI wrapper.
type ControllerOptions struct {
	// Path is the limactl binary path or name.
	Path string
	// Home is the LIMA_HOME directory.
	Home string
	// Environment is additional environment variables.
	Environment map[string]string
	// NamePrefix is a prefix for instance names.
	NamePrefix string
	// WaitDelay is the timeout for cmd.Wait() after context cancellation.
	WaitDelay time.Duration
	// MinVersion is the minimum supported Lima version (pre-parsed).
	MinVersion interfaces.Version
	// MaxVersion is the maximum tested Lima version (pre-parsed).
	MaxVersion interfaces.Version
	// VersionParser parses version strings into abi.GoVersion.
	VersionParser abi.VersionFactory
	// Transport, when non-nil, executes limactl (e.g. an SSHTransport for a
	// remote host). Defaults to a LocalTransport built from the other options.
	Transport Transport
}

// NewController creates a Controller from ControllerOptions.
func NewController(opts ControllerOptions) *Controller {
	controller := &Controller{
		Path:          opts.Path,
		Home:          opts.Home,
		Environment:   opts.Environment,
		NamePrefix:    opts.NamePrefix,
		VersionParser: opts.VersionParser,
		WaitDelay:     opts.WaitDelay,
		MinVersion:    opts.MinVersion,
		MaxVersion:    opts.MaxVersion,
		Transport:     opts.Transport,
		ready:         &readyState{mu: sync.Mutex{}, checked: false},
	}

	if controller.Transport == nil {
		controller.Transport = NewLocalTransport(LocalTransportOptions{
			Path:        opts.Path,
			Home:        opts.Home,
			Environment: opts.Environment,
			WaitDelay:   opts.WaitDelay,
		})
	}

	return controller
}

// RunWithStdin executes Limactl with the given arguments and stdin content.
func (l Controller) RunWithStdin(ctx context.Context, args []string, stdin io.Reader) (string, error) {
	return l.run(ctx, args, stdin)
}

// Run executes Limactl with the given arguments and returns stdout.
func (l Controller) Run(ctx context.Context, args ...string) (string, error) {
	return l.run(ctx, args, nil)
}

// Version returns the installed Limactl version.
//
// Note: on a version-checked Controller this runs --version twice — Run
// triggers checkVersionOnce on first contact, then the actual call runs. No
// production caller exists yet; revisit if one appears.
func (l Controller) Version(ctx context.Context) (abi.GoVersion, error) {
	out, err := l.Run(ctx, "--version")
	if err != nil {
		return abi.GoVersion{}, err
	}

	return parseVersionOutput(l.VersionParser, out)
}

// CheckVersion validates the installed Limactl version against min and max tested constraints.
// Returns a warning string (empty if none) and an error (nil if version is acceptable).
func (l Controller) CheckVersion(ctx context.Context) (string, error) {
	installedVersion, err := l.Version(ctx)
	if err != nil {
		return "", fmt.Errorf("determine Limactl version: %w", err)
	}

	return validateLimactlVersion(installedVersion, l.MinVersion, l.MaxVersion)
}

// validateLimactlVersion checks an installed version against [minVersion, maxVersion].
// Returns a warning string when installed > max (empty otherwise) and an error
// when installed < min.
func validateLimactlVersion(installed abi.GoVersion, minVersion, maxVersion interfaces.Version) (string, error) {
	if installed.LessThan(minVersion) {
		return "", unsupportedLimactlVersionError(installed.Original(), minVersion.Original())
	}

	if installed.GreaterThan(maxVersion) {
		warn := fmt.Sprintf(
			"Limactl version %s exceeds the maximum tested version %s; "+
				"compatibility is unverified",
			installed.Original(), maxVersion.Original())

		return warn, nil
	}

	return "", nil
}

// execLimactl builds the limactl process for the validated binary path.
//
// The binary path is fully resolved and validated by verifyBinarySafe before
// this is called; args is the complete argument vector, built from internal
// values by the caller (never from raw user input). io/exec's default
// argument handling is reproduced explicitly on cmd.Args (the same argv
// exec.Command would produce).
func execLimactl(ctx context.Context, binary string, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, binary)
	cmd.Args = append([]string{binary}, args...)

	return cmd
}

// run executes limactl with the given arguments and optional stdin by
// delegating to the Controller's Transport.
func (l Controller) run(ctx context.Context, args []string, stdin io.Reader) (string, error) {
	transport := l.Transport
	if transport == nil {
		// Zero-value Controllers (built by struct literal, as unit tests do)
		// have no Transport: build one from Controller config on every call.
		// They also have ready == nil, so no version check runs — exactly
		// the historical behavior.
		transport = NewLocalTransport(LocalTransportOptions{
			Path:        l.Path,
			Home:        l.Home,
			Environment: l.Environment,
			WaitDelay:   l.WaitDelay,
		})
	}

	checkErr := l.checkVersionOnce(ctx, transport)
	if checkErr != nil {
		return "", checkErr
	}

	out, runErr := transport.Run(ctx, args, stdin)
	if runErr != nil {
		return out, fmt.Errorf("execute limactl: %w", runErr)
	}

	return out, nil
}

// checkVersionOnce runs the limactl version check on first contact, once per
// Controller, caching success. Failures are not cached: a temporarily
// unreachable limactl is retried on the next operation. This is the version
// check's first production caller (operator decision: local AND remote hosts).
// Re-entrancy is impossible: it calls transport.Run (the transport method),
// never Controller.run.
func (l Controller) checkVersionOnce(ctx context.Context, transport Transport) error {
	if l.ready == nil || l.MinVersion == nil || l.MaxVersion == nil {
		return nil
	}

	l.ready.mu.Lock()
	defer l.ready.mu.Unlock()

	if l.ready.checked {
		return nil
	}

	out, err := transport.Run(ctx, []string{"--version"}, nil)
	if err != nil {
		return fmt.Errorf("determine Limactl version: %w", err)
	}

	installed, err := parseVersionOutput(l.VersionParser, out)
	if err != nil {
		return err
	}

	_, err = validateLimactlVersion(installed, l.MinVersion, l.MaxVersion)
	if err != nil {
		return err
	}

	l.ready.checked = true

	return nil
}

// parseVersionOutput parses `Limactl --version` output of the form "Limactl version 2.2.1".
func parseVersionOutput(factory abi.VersionFactory, out string) (abi.GoVersion, error) {
	fields := strings.Fields(strings.TrimSpace(out))
	if len(fields) < 3 || !strings.EqualFold(fields[0], "limactl") || !strings.EqualFold(fields[1], "version") {
		return abi.GoVersion{}, fmt.Errorf("%w: %q", ErrUnrecognizedVersionOutput, strings.TrimSpace(out))
	}

	parsed, err := factory.Parse(fields[2])
	if err != nil {
		return abi.GoVersion{}, fmt.Errorf("parse version from output: %w", err)
	}

	return parsed, nil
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

// verifyBinarySafe checks that the given limactl binary path is safe to execute:
// the file must exist, be a regular file, and not be world-writable.
// If the path is a symlink, it resolves it and validates the target.
// Returns the resolved path on success.
func verifyBinarySafe(path string) (string, error) {
	return verifyBinarySafeNamed(path, "limactl")
}

// verifyBinarySafeNamed is verifyBinarySafe with an explicit binary name for
// error messages.
func verifyBinarySafeNamed(path, name string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("%s binary %q not found: %w", name, path, err)
	}

	if info.Mode()&os.ModeSymlink != 0 {
		// coverage: macOS ignores chmod on symlinks — permissions always 0755.
		// Only reachable on Linux where symlink permissions can differ.
		if info.Mode().Perm()&0o002 != 0 {
			return path, ErrWorldWritableBinary
		}

		resolved, err := resolveSymlink(path)
		if err != nil {
			// coverage: resolveSymlink fails only if the path is deleted between
			// Lstat and Readlink — a TOCTOU race that cannot be exercised in a test.
			return "", err
		}

		// coverage: TOCTOU race — symlink target deleted between Readlink and Lstat.
		// Theoretically possible but practically untestable.
		info, err = os.Lstat(resolved)
		if err != nil {
			return "", fmt.Errorf("%s binary %q (symlink target) not found: %w", name, resolved, err)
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

	return &commandError{
		Binary:   binary,
		Args:     redactArgs(args),
		ExitCode: exitCode,
		Stdout:   stdout,
		Stderr:   stderr,
		Cause:    runErr,
	}
}

// Lima logrus stderr format:
//
//	time="2026-07-27T07:54:14+02:00" level=error msg="Download failed"
//
// The msg value is a Go-quoted string, so escaped quotes and newlines inside
// it must survive extraction intact.
var logrusLine = regexp.MustCompile(`^time="[^"]*"\s+level=(\w+)\s+msg=(.*)$`)

// logLine is one parsed line of Lima's stderr output.
type logLine struct {
	Level   string
	Message string
}

func (l logLine) String() string {
	if l.Level == "" || l.Level == "info" {
		return l.Message
	}

	return l.Level + ": " + l.Message
}

// sanitizeStderrLines parses Lima stderr into structured lines, dropping
// progress noise and decoding quoted messages. Lines that do not match Lima's
// log format are passed through verbatim.
func sanitizeStderrLines(stderr string) []logLine {
	var out []logLine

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

			out = append(out, logLine{Level: "", Message: line})

			continue
		}

		level := match[1]
		msg := unquoteMessage(match[2])

		if level == "debug" || level == "trace" {
			continue
		}

		out = append(out, logLine{Level: level, Message: msg})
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

// commandError describes a failed limactl invocation. It carries enough
// context to build an actionable diagnostic without leaking secrets: Args are
// redacted at construction time and Stderr is sanitised of Lima's logrus
// decoration.
type commandError struct {
	Binary   string
	Args     []string
	ExitCode int
	Stdout   string
	Stderr   string
	Cause    error
}

func (e *commandError) Error() string {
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
func (e *commandError) Message() string {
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
func (e *commandError) Details() string {
	const maxCommandErrorDetailsLines = 20

	lines := sanitizeStderrLines(e.Stderr)

	if len(lines) > maxCommandErrorDetailsLines {
		lines = lines[len(lines)-maxCommandErrorDetailsLines:]
	}

	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.String())
	}

	return strings.Join(out, "\n")
}

// Unwrap implements the error interface for CommandError.
func (e *commandError) Unwrap() error { return e.Cause }

// hasCommandErrorReason extracts the reason from a commandError and checks
// whether it contains the given substring (case-insensitive).
func hasCommandErrorReason(err error, reason string) bool {
	var cmdErr *commandError
	if !errors.As(err, &cmdErr) {
		return false
	}

	msg := strings.ToLower(cmdErr.Message())

	return strings.Contains(msg, reason)
}

// isErrorReason checks whether err matches a sentinel error or contains a
// reason substring in its command error message.
func isErrorReason(err error, sentinel error, reason string) bool {
	if errors.Is(err, sentinel) {
		return true
	}

	return hasCommandErrorReason(err, reason)
}

// sensitiveKeyPatterns are never written to logs or diagnostics. Matching is on
// the uppercased key as substring, so LIMA_TOKEN and MY_API_KEY both match.
// Defined as a function to avoid global variables.
func sensitiveKeyPatterns() []string {
	return []string{
		"TOKEN", "SECRET", "PASSWORD", "PASSWD", "KEY", "CREDENTIAL", "AUTH",
	}
}

// redactEnvValue reports whether an environment key's value must be hidden.
func redactEnvValue(key string) bool {
	up := strings.ToUpper(key)
	for _, pattern := range sensitiveKeyPatterns() {
		if strings.Contains(up, pattern) {
			return true
		}
	}

	return false
}

// redactArgs returns a loggable copy of an argument list.
//
// Any argument that looks like key=value with a sensitive key is masked.
func redactArgs(args []string) []string {
	out := make([]string, len(args))
	for idx, arg := range args {
		k, _, ok := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if ok && redactEnvValue(k) {
			out[idx] = strings.SplitN(arg, "=", sensitiveArgSplitN)[0] + "=(redacted)"

			continue
		}

		out[idx] = arg
	}

	return out
}

// sortedMap returns a sorted list of "key=value" strings from a map.
// This ensures deterministic environment variable ordering.
func sortedMap(entries map[string]string) []string {
	return helpers.SortedMap(entries)
}

// validateSocketPath checks that an instance name's SSH socket path will fit
// inside UNIX_PATH_MAX for the given LIMA_HOME.
//
// Lima only discovers this at create time and fails mid-apply; checking it up
// front turns a confusing failure into an actionable plan-time error.
func validateSocketPath(name, home string) error {
	// Expand ~ to the real home directory if present.
	if strings.HasPrefix(home, "~") {
		expanded, err := os.UserHomeDir()
		if err == nil {
			home = filepath.Join(expanded, home[2:])
		}
	}

	// The path is: <LIMA_HOME>/<name>/ssh.sock.<random>
	// Counting characters: home + "/" + name + "/" + defaultSSHSockSuffix + random(16)
	total := len(home) + 1 + len(name) + 1 + len(defaultSSHSockSuffix) + defaultSSHSockRandomLen
	if total >= defaultUnixPathMax {
		excess := total - defaultUnixPathMax + 1

		return fmt.Errorf("%w: instance name %q for LIMA_HOME %q: "+
			"socket path is %d characters (limit %d); shorten by %d or use shorter LIMA_HOME",
			ErrSocketPathTooLong, name, home, total, defaultUnixPathMax, excess)
	}

	return nil
}
