package lima

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/abi/interfaces"
)

// Transport executes a logical limactl command on a host. Implementations
// handle their own host prerequisites (remote limactl discovery, version
// check) lazily on first contact. Only the Controller uses transports;
// resources never build command lines.
type Transport interface {
	// Run executes limactl with args (and optional stdin) and returns stdout.
	Run(ctx context.Context, args []string, stdin io.Reader) (string, error)
}

// LocalTransportOptions configures LocalTransport.
type LocalTransportOptions struct {
	// Path is the limactl binary path or name.
	Path string
	// Home is the LIMA_HOME directory.
	Home string
	// Environment is additional environment variables.
	Environment map[string]string
	// WaitDelay is the timeout for cmd.Wait() after context cancellation.
	WaitDelay time.Duration
	// VersionParser parses version strings for the lazy version check.
	VersionParser abi.VersionFactory
	// MinVersion is the minimum supported Lima version (pre-parsed); the
	// version check runs only when both bounds are set.
	MinVersion interfaces.Version
	// MaxVersion is the maximum tested Lima version (pre-parsed).
	MaxVersion interfaces.Version
}

// LocalTransport executes limactl directly on the local host. It preserves
// the historical local behavior: PATH lookup, binary safety verification,
// LIMA_HOME environment, detached process group.
type LocalTransport struct {
	Path          string
	Home          string
	Environment   map[string]string
	WaitDelay     time.Duration
	VersionParser abi.VersionFactory
	MinVersion    interfaces.Version
	MaxVersion    interfaces.Version

	mu    sync.Mutex
	ready bool
}

// NewLocalTransport creates a LocalTransport from options.
func NewLocalTransport(opts LocalTransportOptions) *LocalTransport {
	return &LocalTransport{
		Path:          opts.Path,
		Home:          opts.Home,
		Environment:   opts.Environment,
		WaitDelay:     opts.WaitDelay,
		VersionParser: opts.VersionParser,
		MinVersion:    opts.MinVersion,
		MaxVersion:    opts.MaxVersion,
		mu:            sync.Mutex{},
		ready:         false,
	}
}

// Run implements Transport: the lazy version check runs once on first
// contact, then the command executes.
func (t *LocalTransport) Run(ctx context.Context, args []string, stdin io.Reader) (string, error) {
	err := t.ensureReady(ctx)
	if err != nil {
		return "", err
	}

	return t.exec(ctx, args, stdin)
}

// ensureReady performs the lazy one-time limactl version check for this
// host. Success is cached; failures are retried on the next contact. Skipped
// when no version bounds are configured (zero-value Controllers build a
// fallback transport without bounds, keeping the historical behavior).
func (t *LocalTransport) ensureReady(ctx context.Context) error {
	if t.MinVersion == nil || t.MaxVersion == nil {
		return nil
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if t.ready {
		return nil
	}

	out, err := t.exec(ctx, []string{"--version"}, nil)
	if err != nil {
		return fmt.Errorf("determine Limactl version: %w", err)
	}

	installed, err := parseVersionOutput(t.VersionParser, out)
	if err != nil {
		return err
	}

	_, err = validateLimactlVersion(installed, t.MinVersion, t.MaxVersion)
	if err != nil {
		return err
	}

	t.ready = true

	return nil
}

// exec resolves the binary safely and executes limactl locally. The binary
// path is resolved and validated on every call, matching the historical
// behavior of Controller.run.
func (t *LocalTransport) exec(ctx context.Context, args []string, stdin io.Reader) (string, error) {
	path := t.Path
	if !filepath.IsAbs(path) {
		var err error

		path, err = exec.LookPath(path)
		if err != nil {
			return "", fmt.Errorf("limactl binary not found in PATH: %w", err)
		}
	}

	resolvedPath, err := verifyBinarySafe(path)
	if err != nil {
		return "", err
	}

	var stdout, stderr bytes.Buffer

	cmd := execLimactl(ctx, resolvedPath, args)

	var env []string
	if t.Home != "" {
		env = append(env, "LIMA_HOME="+t.Home)
	}

	env = append(env, sortedMap(t.Environment)...)

	if len(env) > 0 {
		cmd.Env = append(cmd.Env, env...)
	}

	cmd.Env = append(cmd.Env, os.Environ()...)
	cmd.Env = append(cmd.Env, "PATH="+filepath.Dir(path)+string(filepath.ListSeparator)+os.Getenv("PATH"))
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// Prevent Lima from reading from a terminal, which would hang Terraform.
	cmd.Stdin = stdin
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.WaitDelay = t.WaitDelay

	runErr := cmd.Run()
	if runErr != nil {
		return stdout.String(), buildCommandError(ctx, t.Path, args, stdout.String(), stderr.String(), runErr)
	}

	return stdout.String(), nil
}
