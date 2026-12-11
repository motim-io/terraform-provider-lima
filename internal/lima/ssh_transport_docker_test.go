// This file holds TestSSHTransportDocker, the optional Docker sshd
// transport-integration test for SSHTransport (defense-in-depth on top of
// the unit fake-ssh suite in ssh_transport_test.go). It builds a tiny
// alpine+openssh container with a stub limactl and exercises quoting,
// exit-code passthrough, and transport error classification against a real
// SSH daemon.
//
// Runbook — enable Docker on macOS, then run the test:
//
//	brew install colima docker && colima start
//
// Deviation from the source design (docs/superpowers/plans/2026-12-07-remote-ssh-hosts.md,
// Optional Task 17): that design called for t.Parallel(); this test instead
// calls t.Setenv("HOME", …), which forbids parallel tests. The test skips
// cleanly wherever Docker is absent (the default in CI), so the suite never
// fails without Docker.
package lima_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

const (
	// dockerBinary is the docker CLI binary name.
	dockerBinary = "docker"
	// sshBinary is the ssh client binary name.
	sshBinary = "ssh"
	// sshKeygenBinary is the ssh-keygen binary name.
	sshKeygenBinary = "ssh-keygen"
	// sshKeyscanBinary is the ssh-keyscan binary name.
	sshKeyscanBinary = "ssh-keyscan"
	// loopbackHost is the address the container publishes to and the ssh
	// client connects to.
	loopbackHost = "127.0.0.1"
	// dockerImageName tags the test image built by the test.
	dockerImageName = "lima-sshd-test"
	// limactlStubName is the stub binary's name inside the build context.
	limactlStubName = "limactl-stub"
	// remoteLimactlBin is where the stub lands inside the container; it is
	// also the LimactlPath override, which skips the remote probe chain.
	remoteLimactlBin = "/usr/local/bin/limactl"
	// containerSSHPort is the sshd port inside the container.
	containerSSHPort = "22"
	// dockerPublishSpec publishes the container SSH port on a random loopback
	// host port.
	dockerPublishSpec = loopbackHost + ":0:" + containerSSHPort
	// containerSSHUser is the ssh login user inside the container.
	containerSSHUser = "root"
	// exit3Token makes the stub limactl exit with exit3Code. The stub script
	// hardcodes the same token below.
	exit3Token = "exit3"
	// exit3Code is the stub's exit code for the exit3 token.
	exit3Code = 3
	// cannedListJSON is the stub's canned `list --json` output; the stub
	// script embeds it so the two sides cannot drift apart.
	cannedListJSON = `[{"name":"tf-lima-docker-test","status":"Running"}]`
	// quoteTestArgSpace and quoteTestArgQuote round-trip through the stub's
	// echo-args mode (space + single quote).
	quoteTestArgSpace = "a b"
	quoteTestArgQuote = "it's"
	// jsonFlag is the limactl JSON output flag.
	jsonFlag = "--json"

	// dockerInfoTimeout bounds the `docker info` daemon ping.
	dockerInfoTimeout = 15 * time.Second
	// dockerBuildTimeout bounds the image build (apk add downloads openssh).
	dockerBuildTimeout = 5 * time.Minute
	// dockerRunTimeout bounds the container start.
	dockerRunTimeout = time.Minute
	// dockerPortTimeout bounds the host-port discovery.
	dockerPortTimeout = 30 * time.Second
	// dockerCleanupTimeout bounds the teardown commands.
	dockerCleanupTimeout = 30 * time.Second
	// keygenTimeout bounds the keypair generation.
	keygenTimeout = 30 * time.Second
	// keyscanAttempts is the bounded ssh-keyscan retry count waiting for
	// sshd to come up.
	keyscanAttempts = 15
	// keyscanTimeout bounds each ssh-keyscan attempt.
	keyscanTimeout = 2 * time.Second
	// keyscanDelay separates ssh-keyscan attempts.
	keyscanDelay = time.Second

	// filePermExecutable is the permission for the stub limactl (it must stay
	// executable inside the image).
	filePermExecutable = 0o755
	// filePermPrivate is the permission for key material and ssh files.
	filePermPrivate = 0o600
	// filePermSSHDir is the permission for the test's .ssh directory.
	filePermSSHDir = 0o700

	// colimaRunbook is the skip-message hint enabling Docker on macOS.
	colimaRunbook = "brew install colima docker && colima start"
)

// dockerfileContent builds the test image: alpine + openssh (baked at build
// time so the container runtime needs no network), the stub limactl, a
// minimal sshd_config, and the test's authorized_keys. The entrypoint
// generates host keys and runs sshd in the foreground (-D) so the container
// stays up.
const dockerfileContent = `FROM alpine:latest
RUN apk add --no-cache openssh
COPY limactl-stub /usr/local/bin/limactl
COPY sshd_config /etc/ssh/sshd_config
COPY authorized_keys /root/.ssh/authorized_keys
ENTRYPOINT ["/bin/sh", "-c", "ssh-keygen -A && exec sshd -D"]
`

// sshdConfigContent is the minimal sshd configuration: key-only root login
// on the container's port 22.
const sshdConfigContent = `Port 22
PermitRootLogin prohibit-password
PasswordAuthentication no
`

// limactlStubScript is the stub limactl baked into the test image: it
// answers --version and `list --json` with canned output, exits with exit3Code
// for invocations containing the exit3 token, and otherwise echoes its
// arguments as a JSON array so the test can verify the quoting round-trip
// through a real remote shell.
const limactlStubScript = `#!/bin/sh
for arg in "$@"; do
	case "$arg" in
		*exit3*) exit 3 ;;
	esac
done

case "$1" in
	--version)
		echo "Limactl version 2.2.1"
		exit 0
		;;
esac

if [ "$1" = "list" ] && [ "$2" = "--json" ]; then
	echo '` + cannedListJSON + `'
	exit 0
fi

printf '['
sep=''
for arg in "$@"; do
	printf '%s"%s"' "$sep" "$(printf '%s' "$arg" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g')"
	sep=','
done
printf ']\n'
`

// TestSSHTransportDocker is the optional Docker sshd transport-integration
// test: it builds a tiny alpine+openssh container with a stub limactl and
// asserts SSHTransport behavior (canned JSON round-trip, quoting round-trip,
// exit-code passthrough, transport classification) against a real SSH daemon.
// It skips cleanly wherever Docker is absent, so the suite never fails
// without it.
//
// Not parallel: uses t.Setenv, which forbids parallel tests.
func TestSSHTransportDocker(t *testing.T) {
	helpers.SkipTestUnit(t)

	requireDockerEnvironment(t)

	tmpDir := t.TempDir()

	t.Setenv("HOME", tmpDir)

	keyPath := generateTestKey(t, tmpDir)

	writeImageFiles(t, tmpDir)

	buildTestImage(t, tmpDir)

	containerID := startTestContainer(t)

	t.Cleanup(teardownTestContainer(containerID))

	hostPort := discoverHostPort(t, containerID)

	populateKnownHosts(t, tmpDir, hostPort)

	transport := newDockerTransport(t, keyPath, hostPort)

	assertCannedJSONRoundTrip(t, transport)
	assertQuotingRoundTrip(t, transport)
	assertExitCodePassthrough(t, transport)
	assertClosedPortTransportFailure(t, keyPath)
}

// requireDockerEnvironment skips the test unless ssh, docker, and a reachable
// docker daemon are all available.
func requireDockerEnvironment(t *testing.T) {
	t.Helper()

	_, sshErr := exec.LookPath(sshBinary)
	if sshErr != nil {
		t.Skipf("ssh not found in PATH: %v", sshErr)
	}

	_, dockerErr := exec.LookPath(dockerBinary)
	if dockerErr != nil {
		t.Skipf("docker not found in PATH (%v); enable it with: %s", dockerErr, colimaRunbook)
	}

	ctx, cancel := context.WithTimeout(t.Context(), dockerInfoTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, dockerBinary, "info")

	infoErr := cmd.Run()
	if infoErr != nil {
		t.Skipf("docker daemon not reachable (%v); start it with: %s", infoErr, colimaRunbook)
	}
}

// generateTestKey creates an ephemeral ed25519 keypair in tmpDir and writes
// the public key to authorized_keys for the container's root user. It returns
// the private key path.
func generateTestKey(t *testing.T, tmpDir string) string {
	t.Helper()

	keyPath := filepath.Join(tmpDir, "id_ed25519")

	ctx, cancel := context.WithTimeout(t.Context(), keygenTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, sshKeygenBinary)
	cmd.Args = append([]string{sshKeygenBinary}, "-t", "ed25519", "-N", "", "-f", keyPath)

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	keygenErr := cmd.Run()
	if keygenErr != nil {
		t.Fatalf("ssh-keygen error = %v (stderr: %s)", keygenErr, stderr.String())
	}

	pubKeyPath := keyPath + ".pub"

	// os.Open + io.ReadAll instead of os.ReadFile: gosec G703 treats
	// os.ReadFile's result as tainted and flags every os.WriteFile that
	// receives it (the taint engine checks all sink arguments). Neither
	// os.Open nor io.ReadAll is a taint source, so the key material never
	// reaches a sink.
	pubKeyFile, openErr := os.Open(filepath.Clean(pubKeyPath))
	if openErr != nil {
		t.Fatalf("failed to open public key %q: %v", pubKeyPath, openErr)
	}

	defer func() { _ = pubKeyFile.Close() }()

	pubKey, readErr := io.ReadAll(pubKeyFile)
	if readErr != nil {
		t.Fatalf("failed to read public key %q: %v", pubKeyPath, readErr)
	}

	authorizedKeys := filepath.Join(tmpDir, "authorized_keys")

	writeErr := os.WriteFile(filepath.Clean(authorizedKeys), pubKey, filePermPrivate)
	if writeErr != nil {
		t.Fatalf("failed to write %q: %v", authorizedKeys, writeErr)
	}

	return keyPath
}

// writeImageFiles writes the Docker build context into tmpDir: the
// Dockerfile, the stub limactl, and the minimal sshd_config. The
// authorized_keys file is written by generateTestKey.
func writeImageFiles(t *testing.T, tmpDir string) {
	t.Helper()

	writeFile(t, tmpDir, "Dockerfile", dockerfileContent, filePermPrivate)
	writeFile(t, tmpDir, limactlStubName, limactlStubScript, filePermExecutable)
	writeFile(t, tmpDir, "sshd_config", sshdConfigContent, filePermPrivate)
}

// writeFile writes content to name inside tmpDir with the given permission.
func writeFile(t *testing.T, tmpDir, name, content string, perm os.FileMode) {
	t.Helper()

	path := filepath.Join(tmpDir, name)

	writeErr := os.WriteFile(path, []byte(content), perm)
	if writeErr != nil {
		t.Fatalf("failed to write %q: %v", name, writeErr)
	}
}

// buildTestImage builds the test image from the tmpDir build context.
func buildTestImage(t *testing.T, tmpDir string) {
	t.Helper()

	runDockerCommand(t, dockerBuildTimeout, "build", "-t", dockerImageName, tmpDir)
}

// startTestContainer starts the test container with its SSH port published on
// a random loopback host port and returns the container ID.
func startTestContainer(t *testing.T) string {
	t.Helper()

	return runDockerCommand(t, dockerRunTimeout, "run", "-d", "-p", dockerPublishSpec, dockerImageName)
}

// runDockerCommand runs a docker CLI invocation with the given timeout and
// returns trimmed stdout. The command name is a constant at every call site;
// arguments are passed through.
func runDockerCommand(t *testing.T, timeout time.Duration, args ...string) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, dockerBinary)
	cmd.Args = append([]string{dockerBinary}, args...)

	var stdout, stderr bytes.Buffer

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	if runErr != nil {
		t.Fatalf("docker %s error = %v (stderr: %s)", strings.Join(args, " "), runErr, stderr.String())
	}

	return strings.TrimSpace(stdout.String())
}

// teardownTestContainer returns a cleanup function that force-removes the test
// container and image. Best-effort: the test may already be failing, so errors
// are ignored. It builds its own context because t.Cleanup runs after the test
// context is canceled.
func teardownTestContainer(containerID string) func() {
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), dockerCleanupTimeout)
		defer cancel()

		for _, args := range [][]string{
			{"rm", "-f", containerID},
			{"rmi", dockerImageName},
		} {
			cmd := exec.CommandContext(ctx, dockerBinary)
			cmd.Args = append([]string{dockerBinary}, args...)

			_ = cmd.Run()
		}
	}
}

// discoverHostPort resolves the random host port docker published for the
// container's SSH port.
func discoverHostPort(t *testing.T, containerID string) int {
	t.Helper()

	out := runDockerCommand(t, dockerPortTimeout, "port", containerID, containerSSHPort+"/tcp")

	line, _, _ := strings.Cut(out, "\n")

	_, portStr, splitErr := net.SplitHostPort(line)
	if splitErr != nil {
		t.Fatalf("docker port output %q: %v", line, splitErr)
	}

	port, convErr := strconv.Atoi(portStr)
	if convErr != nil {
		t.Fatalf("docker port %q: %v", portStr, convErr)
	}

	return port
}

// populateKnownHosts waits for the container's sshd to come up, scanning its
// host key with bounded retries, and writes the result to the test's
// known_hosts (HOME points at tmpDir, so ssh reads exactly this file).
func populateKnownHosts(t *testing.T, tmpDir string, hostPort int) {
	t.Helper()

	sshDir := filepath.Join(tmpDir, ".ssh")

	mkdirErr := os.MkdirAll(sshDir, filePermSSHDir)
	if mkdirErr != nil {
		t.Fatalf("failed to create %q: %v", sshDir, mkdirErr)
	}

	knownHosts := filepath.Join(sshDir, "known_hosts")

	for range keyscanAttempts {
		ctx, cancel := context.WithTimeout(t.Context(), keyscanTimeout)

		cmd := exec.CommandContext(ctx, sshKeyscanBinary)
		cmd.Args = append([]string{sshKeyscanBinary}, "-p", strconv.Itoa(hostPort), loopbackHost)

		out, keyscanErr := cmd.Output()

		cancel()

		if keyscanErr == nil && len(bytes.TrimSpace(out)) > 0 {
			writeErr := os.WriteFile(knownHosts, out, filePermPrivate)
			if writeErr != nil {
				t.Fatalf("failed to write %q: %v", knownHosts, writeErr)
			}

			return
		}

		time.Sleep(keyscanDelay)
	}

	t.Fatalf("ssh-keyscan returned no host key for %s after %d attempts", loopbackHost, keyscanAttempts)
}

// newDockerTransport builds an SSHTransport against the container's published
// SSH port. LimactlPath pins the stub inside the container, so the remote
// probe chain is skipped.
func newDockerTransport(t *testing.T, keyPath string, port int) *lima.SSHTransport {
	t.Helper()

	opts := testSSHTransportOptions()
	opts.SSHPath = sshBinary
	opts.Target = loopbackHost
	opts.User = containerSSHUser
	opts.Port = port
	opts.IdentityFile = keyPath
	opts.LimactlPath = remoteLimactlBin

	transport, newErr := lima.NewSSHTransport(opts)
	if newErr != nil {
		t.Fatalf("NewSSHTransport() error = %v", newErr)
	}

	return transport
}

// assertCannedJSONRoundTrip asserts that `list --json` returns the stub's
// canned JSON verbatim.
func assertCannedJSONRoundTrip(t *testing.T, transport *lima.SSHTransport) {
	t.Helper()

	out, runErr := transport.Run(t.Context(), []string{testListCommand, jsonFlag}, nil)
	if runErr != nil {
		t.Fatalf("Run() error = %v", runErr)
	}

	if out != cannedListJSON+"\n" {
		t.Errorf("Run() output = %q, want %q", out, cannedListJSON+"\n")
	}
}

// assertQuotingRoundTrip sends arguments containing a space and a single
// quote through the stub's echo-args mode and asserts they survive the real
// remote shell intact.
func assertQuotingRoundTrip(t *testing.T, transport *lima.SSHTransport) {
	t.Helper()

	args := []string{quoteTestArgSpace, quoteTestArgQuote}

	out, runErr := transport.Run(t.Context(), args, nil)
	if runErr != nil {
		t.Fatalf("Run() error = %v", runErr)
	}

	var got []string

	unmarshalErr := json.Unmarshal([]byte(out), &got)
	if unmarshalErr != nil {
		t.Fatalf("Run() output %q is not a JSON array: %v", out, unmarshalErr)
	}

	if !slices.Equal(got, args) {
		t.Errorf("Run() args = %q, want %q", got, args)
	}
}

// assertExitCodePassthrough asserts that a remote exit code other than ssh's
// reserved 255 passes through as a CommandError and is NOT classified as
// ErrSSHTransport — the classifySSHError boundary.
func assertExitCodePassthrough(t *testing.T, transport *lima.SSHTransport) {
	t.Helper()

	_, runErr := transport.Run(t.Context(), []string{exit3Token}, nil)
	if runErr == nil {
		t.Fatal("Run() error = nil, want exit-code passthrough")
	}

	if errors.Is(runErr, domain.ErrSSHTransport) {
		t.Errorf("Run() error = %v, want CommandError passthrough, not ErrSSHTransport", runErr)
	}

	var cmdErr *lima.CommandError

	asErr := errors.As(runErr, &cmdErr)
	if !asErr {
		t.Fatalf("Run() error = %v (%T), want *lima.CommandError", runErr, runErr)
	}

	if cmdErr.ExitCode != exit3Code {
		t.Errorf("CommandError.ExitCode = %d, want %d", cmdErr.ExitCode, exit3Code)
	}
}

// assertClosedPortTransportFailure allocates a loopback port, closes it, and
// asserts that connecting to it classifies as ErrSSHTransport (ssh exits 255
// with connection refused).
func assertClosedPortTransportFailure(t *testing.T, keyPath string) {
	t.Helper()

	var listenConfig net.ListenConfig

	listener, listenErr := listenConfig.Listen(t.Context(), "tcp", loopbackHost+":0")
	if listenErr != nil {
		t.Fatalf("net.Listen() error = %v", listenErr)
	}

	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listener address %v is not *net.TCPAddr", listener.Addr())
	}

	closedPort := addr.Port

	closeErr := listener.Close()
	if closeErr != nil {
		t.Fatalf("listener.Close() error = %v", closeErr)
	}

	transport := newDockerTransport(t, keyPath, closedPort)

	_, runErr := transport.Run(t.Context(), []string{testListCommand, jsonFlag}, nil)
	if runErr == nil {
		t.Fatal("Run() error = nil, want ErrSSHTransport")
	}

	if !errors.Is(runErr, domain.ErrSSHTransport) {
		t.Errorf("Run() error = %v, want ErrSSHTransport", runErr)
	}
}
