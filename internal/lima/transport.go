package lima

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// Transport executes a logical limactl command on a host. Implementations
// handle their own host prerequisites (remote limactl discovery) lazily on
// first contact. Only the Controller uses transports; resources never build
// command lines.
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
}

// LocalTransport executes limactl directly on the local host. It preserves
// the historical local behavior: PATH lookup, binary safety verification,
// LIMA_HOME environment, detached process group.
type LocalTransport struct {
	Path        string
	Home        string
	Environment map[string]string
	WaitDelay   time.Duration
}

// NewLocalTransport creates a LocalTransport from options.
func NewLocalTransport(opts LocalTransportOptions) *LocalTransport {
	return &LocalTransport{
		Path:        opts.Path,
		Home:        opts.Home,
		Environment: opts.Environment,
		WaitDelay:   opts.WaitDelay,
	}
}

// Run implements Transport: resolves the binary safely and executes limactl
// locally. The binary path is resolved and validated on every call, matching
// the historical behavior of Controller.run.
func (t *LocalTransport) Run(ctx context.Context, args []string, stdin io.Reader) (string, error) {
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

	cmd := execValidatedBinary(ctx, resolvedPath, args)

	// Explicit configuration wins over the inherited environment: os/exec
	// keeps the last value for duplicate keys, so the inherited environment
	// goes first and the explicit entries are appended after it —
	// attribute > environment map > inherited. The PATH line stays last so
	// the resolved binary's directory always precedes the inherited PATH.
	cmd.Env = append(cmd.Env, os.Environ()...)
	cmd.Env = append(cmd.Env, helpers.SortedMap(t.Environment)...)

	if t.Home != "" {
		cmd.Env = append(cmd.Env, "LIMA_HOME="+t.Home)
	}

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

// execValidatedBinary builds a process for an already-validated binary path
// (limactl for LocalTransport, ssh for SSHTransport). The binary path is fully
// resolved and validated by verifyBinarySafe(Named) before this is called;
// args is the complete argument vector, built from internal values by the
// caller (never from raw user input). The binary path arrives as a parameter
// so the exec call never sees a call-derived variable (gosec G204). io/exec's
// default argument handling is reproduced explicitly on cmd.Args (the same
// argv exec.Command would produce).
func execValidatedBinary(ctx context.Context, binary string, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, binary)
	cmd.Args = append([]string{binary}, args...)

	return cmd
}
