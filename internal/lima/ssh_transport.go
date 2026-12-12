package lima

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// SSHTransportOptions configures SSHTransport.
type SSHTransportOptions struct {
	// SSHPath is the ssh binary path or name. Defaults to "ssh".
	SSHPath string
	// Target is the remote hostname (required). May be user@host.
	Target string
	// User overrides the ssh-config user; prepended as user@target.
	// Cannot be combined with a user@host Target.
	User string
	// Port is the ssh port; values > 0 map to ssh -p, otherwise ssh's default.
	Port int
	// IdentityFile maps to ssh -i.
	IdentityFile string
	// LimactlPath fixes the remote limactl binary; empty → probe chain.
	LimactlPath string
	// Home is the remote LIMA_HOME.
	Home string
	// Environment is additional environment inlined into the remote command.
	Environment map[string]string
	// WaitDelay is the timeout for cmd.Wait() after context cancellation.
	// Defaults to the limactl wait delay.
	WaitDelay time.Duration
}

// SSHTransport executes limactl on a remote host by wrapping each command in
// ssh. Authentication, host-key verification, and everything else ssh-config
// related are delegated to the user's SSH setup (~/.ssh/config, known_hosts,
// agent); the provider never manages SSH identities and no key material
// enters state. The remote limactl binary's safety is the host owner's
// responsibility — resolveBinaryTarget guards only the LOCAL binaries the
// provider execs (limactl for LocalTransport, ssh for this transport).
type SSHTransport struct {
	sshPath      string
	target       string // resolved user@host
	port         int
	identityFile string
	home         string
	environment  map[string]string
	waitDelay    time.Duration

	mu          sync.Mutex
	limactlPath string // override or discovered remote limactl path

	// shimWarn guards the once-per-instance mise shim warning (see
	// warnShimDispatch): ssh is resolved on every runRemote, so a per-call
	// warning would be noise.
	shimWarn sync.Once
}

// NewSSHTransport creates an SSHTransport from options.
func NewSSHTransport(opts SSHTransportOptions) (*SSHTransport, error) {
	if opts.Target == "" {
		return nil, ErrSSHTargetRequired
	}

	target := opts.Target

	if opts.User != "" {
		if strings.Contains(target, "@") {
			return nil, fmt.Errorf("%w: cannot set both user %q and user@host target %q",
				ErrSSHUserTargetConflict, opts.User, target)
		}

		target = opts.User + "@" + target
	}

	sshPath := opts.SSHPath
	if sshPath == "" {
		sshPath = defaultSSHBinary
	}

	waitDelay := opts.WaitDelay
	if waitDelay <= 0 {
		waitDelay = limactlWaitDelay
	}

	return &SSHTransport{
		sshPath:      sshPath,
		target:       target,
		port:         opts.Port,
		identityFile: opts.IdentityFile,
		home:         opts.Home,
		environment:  opts.Environment,
		waitDelay:    waitDelay,
		mu:           sync.Mutex{},
		limactlPath:  opts.LimactlPath,
		shimWarn:     sync.Once{},
	}, nil
}

// sshQuote quotes s for a POSIX shell: single quotes wrap the value and each
// embedded single quote becomes the sequence quote-backslash-quote-quote,
// which closes the string, escapes a literal quote, and reopens it. Used for
// every part of the remote command so spaces and metacharacters survive the
// remote shell.
func sshQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// remoteLimactlProbes locate limactl on a remote host, in order: shell PATH,
// Homebrew, then the historical /usr/local location.
func remoteLimactlProbes() []string {
	return []string{
		"command -v limactl 2>/dev/null",
		"test -x /opt/homebrew/bin/limactl && echo /opt/homebrew/bin/limactl",
		"test -x /usr/local/bin/limactl && echo /usr/local/bin/limactl",
	}
}

// sshFailurePatterns returns the stderr substrings (lowercase) that mark a
// failure as ssh-level rather than remote-limactl-level.
func sshFailurePatterns() []string {
	return []string{
		"permission denied",
		"host key verification failed",
		"connection refused",
		"connection timed out",
		"no route to host",
		"could not resolve hostname",
	}
}

// classifySSHError wraps transport-level ssh failures (exit 255 or a known
// ssh-level stderr pattern) with ErrSSHTransport. Remote command failures
// (exit codes 1-254 without a pattern) pass through untouched.
func classifySSHError(err error) error {
	cmdErr, ok := errors.AsType[*commandError](err)
	if !ok {
		return err
	}

	if cmdErr.ExitCode == sshTransportExitCode {
		return fmt.Errorf("%w: %w", ErrSSHTransport, err)
	}

	lowerStderr := strings.ToLower(cmdErr.Stderr)

	for _, pattern := range sshFailurePatterns() {
		if strings.Contains(lowerStderr, pattern) {
			return fmt.Errorf("%w: %w", ErrSSHTransport, err)
		}
	}

	return err
}

// Run implements Transport: discovers the remote limactl on first contact,
// then executes it through ssh.
func (t *SSHTransport) Run(ctx context.Context, args []string, stdin io.Reader) (string, error) {
	discoverErr := t.discoverLimactl(ctx)
	if discoverErr != nil {
		return "", discoverErr
	}

	stdout, err := t.runRemote(ctx, t.buildRemoteCommand(args), stdin)
	if err != nil {
		return stdout, classifySSHError(err)
	}

	return stdout, nil
}

// discoverLimactl resolves the remote limactl path once. The configured
// override (set at construction) wins; otherwise the probe chain runs.
// Success is cached; failures are retried on the next contact.
func (t *SSHTransport) discoverLimactl(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.limactlPath != "" {
		return nil
	}

	for _, probe := range remoteLimactlProbes() {
		out, err := t.runRemote(ctx, probe, nil)
		if err != nil {
			// Local ssh problems (binary missing or unsafe) cannot be fixed
			// by probing further; surface them directly.
			_, ok := errors.AsType[*commandError](err)
			if !ok {
				return err
			}

			classified := classifySSHError(err)
			if errors.Is(classified, ErrSSHTransport) {
				// ssh itself failed; probing further is pointless.
				return classified
			}

			continue // probe failed: binary not there, try the next location
		}

		if found := strings.TrimSpace(out); found != "" {
			t.limactlPath = found

			return nil
		}
	}

	return fmt.Errorf("%w: %s: set limactl_path for this host in the provider configuration",
		ErrRemoteLimactlNotFound, t.target)
}

// buildRemoteCommand assembles the remote shell command:
//
//	env 'LIMA_HOME=/x' '/opt/homebrew/bin/limactl' 'list' '--json'
//
// Every part is single-quoted; environment assignments are sorted for
// determinism (Environment entries override LIMA_HOME on key collision).
func (t *SSHTransport) buildRemoteCommand(args []string) string {
	env := make(map[string]string, len(t.environment)+1)
	if t.home != "" {
		env["LIMA_HOME"] = t.home
	}

	maps.Copy(env, t.environment)

	parts := make([]string, 0, len(env))
	parts = append(parts, "env")

	for _, assignment := range helpers.SortedMap(env) {
		parts = append(parts, sshQuote(assignment))
	}

	parts = append(parts, sshQuote(t.limactlPath))

	for _, arg := range args {
		parts = append(parts, sshQuote(arg))
	}

	return strings.Join(parts, " ")
}

// runRemote executes one command on the remote host through ssh. ssh is
// resolved with LookPath + resolveBinaryTarget like the local binary;
// args after the target are joined by ssh into the remote command string.
func (t *SSHTransport) runRemote(ctx context.Context, remoteCmd string, stdin io.Reader) (string, error) {
	path := t.sshPath
	if !filepath.IsAbs(path) {
		var err error

		path, err = exec.LookPath(path)
		if err != nil {
			return "", fmt.Errorf("ssh binary not found in PATH: %w", err)
		}
	}

	execPath, argv0, err := resolveBinaryTarget(path, defaultSSHBinary)
	if err != nil {
		return "", err
	}

	// argv[0] differs from the exec path only in the shim case: the
	// validated target is the mise multi-call dispatcher, exec'd with
	// argv[0] set to the invoked name so it dispatches to the correct CLI.
	// Warn once per transport instance.
	if argv0 != execPath {
		warnShimDispatch(&t.shimWarn, path, execPath, argv0)
	}

	args := []string{"-o", "BatchMode=yes"}
	if t.port > 0 {
		args = append(args, "-p", strconv.Itoa(t.port))
	}

	if t.identityFile != "" {
		args = append(args, "-i", t.identityFile)
	}

	args = append(args, t.target, remoteCmd)

	var stdout, stderr bytes.Buffer

	cmd := execValidatedBinary(ctx, execPath, argv0, args)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// stdin is forwarded by ssh to the remote command.
	cmd.Stdin = stdin
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.WaitDelay = t.waitDelay

	runErr := cmd.Run()
	if runErr != nil {
		return stdout.String(), buildCommandError(ctx, "ssh", args, stdout.String(), stderr.String(), runErr)
	}

	return stdout.String(), nil
}
