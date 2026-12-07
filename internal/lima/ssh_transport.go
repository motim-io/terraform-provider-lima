package lima

import (
	"fmt"
	"strings"
	"time"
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
// responsibility — verifyBinarySafe guards only the LOCAL binaries the
// provider execs (limactl for LocalTransport, ssh for this transport).
type SSHTransport struct {
	sshPath      string
	target       string // resolved user@host
	port         int
	identityFile string
	home         string
	environment  map[string]string
	waitDelay    time.Duration
	limactlPath  string // override or discovered remote limactl path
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
		limactlPath:  opts.LimactlPath,
	}, nil
}

// sshQuote quotes s for a POSIX shell: single quotes wrap the value and each
// embedded single quote becomes '\”. Used for every part of the remote
// command so spaces and metacharacters survive the remote shell.
func sshQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
