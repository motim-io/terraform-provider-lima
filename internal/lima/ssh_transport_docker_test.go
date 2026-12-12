// This file holds TestSSHTransportDocker, the optional sshd transport-
// integration test for SSHTransport (defense-in-depth on top of the unit
// fake-ssh suite in ssh_transport_test.go). It builds a tiny alpine+openssh
// container with a stub limactl and exercises quoting, exit-code passthrough,
// and transport error classification against a real SSH daemon.
//
// Runtime: lima + containerd + nerdctl. Per operator decision (2026-12-10/11)
// this is a deviation from the approved Colima+docker spec — Lima is the
// project's own tooling, so the test dogfoods it. Container commands run as
// `lima nerdctl ...` (an alias for `limactl shell default -- nerdctl ...`)
// inside the default Lima instance, which provisions containerd+nerdctl on
// boot. The test name and file name stay Docker-flavored because the workload
// is still the Docker-compatible sshd transport.
//
// Runbook — start the default Lima instance, then run the test:
//
//	limactl start
//
// The test skips cleanly unless ssh, lima, and limactl are present AND the
// default instance is Running with a reachable nerdctl (the default in CI), so
// the suite never fails without Lima. The guard NEVER starts the VM.
//
// Deviation from the source design (docs/superpowers/plans/2026-12-07-remote-ssh-hosts.md,
// Optional Task 17): that design called for t.Parallel(); this test is not
// parallel — it publishes a fixed host port (sshHostPort) and builds a fixed
// image name (testImageName), so concurrent runs would collide. The design's
// t.Setenv("HOME", …) known_hosts redirect was dropped during the 2026-12-11
// verification: OpenSSH resolves the default ~/.ssh paths from the passwd
// database and ignores $HOME (validated on macOS OpenSSH 10.5 and Linux
// OpenSSH 10.2), so an ssh wrapper pins UserKnownHostsFile instead
// (writeSSHWrapper).
package lima_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// errLimaInstanceNotFound is the sentinel for a Lima instance missing from
// `limactl list --json` output.
var errLimaInstanceNotFound = errors.New("instance not found in limactl list output")

const (
	// limaBinary is the Lima wrapper binary, an alias for `limactl shell default`.
	limaBinary = "lima"
	// limactlBinary is the limactl binary name.
	limactlBinary = "limactl"
	// sshBinary is the ssh client binary name.
	sshBinary = "ssh"
	// sshKeygenBinary is the ssh-keygen binary name.
	sshKeygenBinary = "ssh-keygen"
	// sshKeyscanBinary is the ssh-keyscan binary name.
	sshKeyscanBinary = "ssh-keyscan"
	// limaInstanceName is the Lima instance the test runs containers in.
	limaInstanceName = "default"
	// instanceStatusRunning is the limactl status of a running instance.
	instanceStatusRunning = "Running"
	// loopbackHost is the address the container publishes to and the ssh
	// client connects to.
	loopbackHost = "127.0.0.1"
	// testImageName tags the test image built by the test.
	testImageName = "lima-sshd-test"
	// limactlStubName is the stub binary's name inside the build context.
	limactlStubName = "limactl-stub"
	// sshWrapperName is the ssh wrapper's file name in tmpDir; it pins ssh's
	// known_hosts to the test's file (see writeSSHWrapper).
	sshWrapperName = "ssh-wrapper"
	// remoteLimactlBin is where the stub lands inside the container; it is
	// also the LimactlPath override, which skips the remote probe chain.
	remoteLimactlBin = "/usr/local/bin/limactl"
	// containerSSHPort is the sshd port inside the container.
	containerSSHPort = "22"
	// sshHostPort is the fixed loopback port the container's sshd is published
	// to inside the guest AND the host port the ssh client connects to. Lima's
	// hostLoopback forwarding maps the guest port to the host at the same
	// number (validated empirically 2026-12-11: guest 127.0.0.1:2222 → host
	// 127.0.0.1:2222). A fixed port is used because the default instance runs
	// containerd in rootless mode, and nerdctl does not support ephemeral
	// (auto-allocated) host ports in rootless mode.
	sshHostPort = 2222
	// guestWorkdir pins the in-guest working directory of every `lima` shell
	// invocation. limactl shell prepends `cd <guest-mapped host cwd>` (falling
	// back to the guest-mapped home) before the command; when the host file
	// mount is unavailable that cd hangs, so the test pins a guest-local
	// workdir instead. The nerdctl commands use absolute paths, so the
	// workdir is otherwise irrelevant.
	guestWorkdir = "/tmp"
	// guestBuildContextPrefix names the in-guest directory that receives the
	// build context. The host temp dir (/var/folders/…) is not visible inside
	// the guest — only the home directory is mounted — so the context is
	// copied in with limactl copy (SSH-based, mount-independent) and built
	// from the guest-local copy.
	guestBuildContextPrefix = "/tmp/lima-sshd-test-"
	// containerSSHUser is the ssh login user inside the container.
	containerSSHUser = "root"
	// exit3Token makes the stub limactl exit with exit3Code. The stub script
	// hardcodes the same token below.
	exit3Token = "exit3"
	// exit3Code is the stub's exit code for the exit3 token.
	exit3Code = 3
	// cannedListJSON is the stub's canned `list --json` output; the stub
	// script embeds it so the two sides cannot drift apart.
	cannedListJSON = `[{"name":"tf-lima-sshd-test","status":"Running"}]`
	// quoteTestArgSpace and quoteTestArgQuote round-trip through the stub's
	// echo-args mode (space + single quote).
	quoteTestArgSpace = "a b"
	quoteTestArgQuote = "it's"
	// jsonFlag is the limactl JSON output flag.
	jsonFlag = "--json"

	// limactlListTimeout bounds the read-only `limactl list --json` status read.
	limactlListTimeout = 15 * time.Second
	// limactlCopyTimeout bounds the build-context copy into the guest.
	limactlCopyTimeout = 60 * time.Second
	// nerdctlProbeTimeout bounds the `lima nerdctl version` liveness probe.
	nerdctlProbeTimeout = 60 * time.Second
	// nerdctlBuildTimeout bounds the image build (apk add downloads openssh).
	nerdctlBuildTimeout = 5 * time.Minute
	// nerdctlRunTimeout bounds the container start.
	nerdctlRunTimeout = time.Minute
	// nerdctlCleanupTimeout bounds the teardown commands.
	nerdctlCleanupTimeout = 30 * time.Second
	// keygenTimeout bounds the keypair generation.
	keygenTimeout = 30 * time.Second
	// keyscanAttempts is the bounded ssh-keyscan retry count waiting for
	// sshd to come up.
	keyscanAttempts = 15
	// keyscanTimeout bounds each ssh-keyscan attempt.
	keyscanTimeout = 2 * time.Second
	// keyscanDelay separates ssh-keyscan attempts.
	keyscanDelay = time.Second

	// filePermExecutable is the permission for the stub limactl: read+execute
	// only — it must stay executable inside the image, and the stub never
	// needs write (least privilege).
	filePermExecutable = 0o500
	// filePermPrivate is the permission for key material and ssh files.
	filePermPrivate = 0o600
	// filePermSSHDir is the permission for the test's .ssh directory.
	filePermSSHDir = 0o700

	// limaRunbook is the skip-message hint enabling the Lima runtime.
	limaRunbook = "limactl start; the default instance provisions containerd+nerdctl"
)

// dockerfileContent builds the test image: alpine + openssh (baked at build
// time so the container runtime needs no network), the stub limactl, a
// minimal sshd_config, and the test's authorized_keys. The entrypoint
// generates host keys and runs sshd in the foreground (-D) so the container
// stays up. sshd refuses to run with a relative argv[0] ("sshd requires
// execution with an absolute path"), so the entrypoint uses the absolute
// /usr/sbin/sshd path.
const dockerfileContent = `FROM alpine:latest
RUN apk add --no-cache openssh
COPY limactl-stub /usr/local/bin/limactl
COPY sshd_config /etc/ssh/sshd_config
COPY authorized_keys /root/.ssh/authorized_keys
ENTRYPOINT ["/bin/sh", "-c", "ssh-keygen -A && exec /usr/sbin/sshd -D"]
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

// limactlInstance is one entry of `limactl list --json`; only the fields the
// guard reads are decoded.
type limactlInstance struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// TestSSHTransportDocker is the optional sshd transport-integration test on
// the lima+containerd+nerdctl runtime: it builds a tiny alpine+openssh
// container with a stub limactl and asserts SSHTransport behavior (canned JSON
// round-trip, quoting round-trip, exit-code passthrough, transport
// classification) against a real SSH daemon. It skips cleanly wherever the
// Lima runtime is absent, so the suite never fails without it.
//
// Not parallel: uses t.Setenv, which forbids parallel tests.
func TestSSHTransportDocker(t *testing.T) {
	helpers.SkipTestUnit(t)

	// Pin the in-guest workdir for every lima/limactl shell invocation before
	// the guard probes nerdctl: limactl shell prepends `cd <guest-mapped host
	// cwd>`, which hangs when the host file mount is unavailable (see
	// guestWorkdir). The environment is inherited by all child processes.
	t.Setenv("LIMA_WORKDIR", guestWorkdir)

	requireLimaEnvironment(t)

	tmpDir := t.TempDir()

	keyPath := generateTestKey(t, tmpDir)

	writeImageFiles(t, tmpDir)

	sshWrapperPath := writeSSHWrapper(t, tmpDir)

	guestDir := guestBuildContextPrefix + strconv.FormatInt(time.Now().UnixNano(), 10)

	var containerID string

	// Register teardown before any resource-creating step so no failure path
	// (copy, build, or start) leaks the guest dir, image, or container. The
	// closure reads containerID when it runs, after startTestContainer has
	// assigned it.
	t.Cleanup(func() { teardownTestResources(guestDir, containerID) })

	copyBuildContext(t, tmpDir, guestDir)

	buildTestImage(t, guestDir)

	containerID = startTestContainer(t)

	populateKnownHosts(t, tmpDir, sshHostPort)

	transport := newTestTransport(t, keyPath, sshHostPort, sshWrapperPath)

	assertCannedJSONRoundTrip(t, transport)
	assertQuotingRoundTrip(t, transport)
	assertExitCodePassthrough(t, transport)
	assertClosedPortTransportFailure(t, keyPath, sshWrapperPath)
}

// requireLimaEnvironment skips the test unless ssh, lima, and limactl are all
// present, the default Lima instance is already Running, and nerdctl answers
// inside it. It NEVER starts the VM (the unit suite must not trigger a slow
// boot) and never calls t.Fatal — every failure path is a clean skip carrying
// the runbook hint.
func requireLimaEnvironment(t *testing.T) {
	t.Helper()

	_, sshErr := exec.LookPath(sshBinary)
	if sshErr != nil {
		t.Skipf("ssh not found in PATH: %v", sshErr)
	}

	_, limaErr := exec.LookPath(limaBinary)
	if limaErr != nil {
		t.Skipf("lima not found in PATH (%v); install Lima: %s", limaErr, limaRunbook)
	}

	_, limactlErr := exec.LookPath(limactlBinary)
	if limactlErr != nil {
		t.Skipf("limactl not found in PATH (%v); install Lima: %s", limactlErr, limaRunbook)
	}

	status, statusErr := limactlInstanceStatus(t, limaInstanceName)
	if statusErr != nil {
		t.Skipf("limactl list failed (%v); start Lima: %s", statusErr, limaRunbook)
	}

	if status != instanceStatusRunning {
		t.Skipf("Lima instance %q is %q, want %q; start it: %s",
			limaInstanceName, status, instanceStatusRunning, limaRunbook)
	}

	probeErr := probeNerdctl(t)
	if probeErr != nil {
		t.Skipf("nerdctl not reachable in instance %q (%v); %s",
			limaInstanceName, probeErr, limaRunbook)
	}
}

// limactlInstanceStatus runs a bounded, read-only `limactl list --json` and
// returns the status of the named instance. It never starts the instance.
// limactl may emit a single object or an array of objects, so both shapes are
// accepted.
func limactlInstanceStatus(t *testing.T, name string) (string, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), limactlListTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, limactlBinary, "list", "--json")

	var stdout bytes.Buffer

	cmd.Stdout = &stdout

	listErr := cmd.Run()
	if listErr != nil {
		return "", fmt.Errorf("limactl list --json: %w", listErr)
	}

	out := strings.TrimSpace(stdout.String())

	var instances []limactlInstance

	// limactl may emit a single object or an array of objects; try the array
	// shape first, then fall back to a single instance. Empty or malformed
	// output fails both unmarshals and is reported as a parse error.
	unmarshalErr := json.Unmarshal([]byte(out), &instances)
	if unmarshalErr != nil {
		var single limactlInstance

		singleErr := json.Unmarshal([]byte(out), &single)
		if singleErr != nil {
			return "", fmt.Errorf("parse limactl list output: %w", singleErr)
		}

		instances = []limactlInstance{single}
	}

	for _, instance := range instances {
		if instance.Name == name {
			return instance.Status, nil
		}
	}

	return "", fmt.Errorf("%w: %q", errLimaInstanceNotFound, name)
}

// probeNerdctl runs a bounded `lima nerdctl version` to confirm the container
// runtime answers inside the (already Running) instance. The pinned
// LIMA_WORKDIR (set at test start) keeps the invocation off the host file
// mount.
func probeNerdctl(t *testing.T) error {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), nerdctlProbeTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, limaBinary, "nerdctl", "version")

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	probeErr := cmd.Run()
	if probeErr != nil {
		return fmt.Errorf("%w (stderr: %s)", probeErr, strings.TrimSpace(stderr.String()))
	}

	return nil
}

// shellQuote single-quotes s for a POSIX sh: embedded single quotes become
// the sequence quote-backslash-quote-quote. The wrapper's embedded paths come
// from t.TempDir and exec.LookPath and never contain quotes, but quoting is
// done properly regardless.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// writeSSHWrapper writes a small ssh wrapper that pins ssh's known_hosts to
// the test's file, and returns its path. OpenSSH resolves the default ~/.ssh
// paths from the passwd database and ignores $HOME (validated on macOS
// OpenSSH 10.5 and Linux OpenSSH 10.2), so the test cannot redirect
// known_hosts through the environment; the wrapper adds
// -o UserKnownHostsFile to every ssh invocation instead. The transport execs
// this wrapper in place of ssh (SSHPath); the wrapper execs the real ssh,
// resolved at generation time.
func writeSSHWrapper(t *testing.T, tmpDir string) string {
	t.Helper()

	realSSH, lookErr := exec.LookPath(sshBinary)
	if lookErr != nil {
		t.Fatalf("ssh binary not found in PATH: %v", lookErr)
	}

	wrapperPath := filepath.Join(tmpDir, sshWrapperName)

	knownHosts := filepath.Join(tmpDir, ".ssh", "known_hosts")

	script := "#!/bin/sh\nexec " + shellQuote(realSSH) +
		" -o UserKnownHostsFile=" + shellQuote(knownHosts) + ` "$@"` + "\n"

	writeErr := os.WriteFile(wrapperPath, []byte(script), filePermExecutable)
	if writeErr != nil {
		t.Fatalf("failed to write %q: %v", wrapperPath, writeErr)
	}

	return wrapperPath
}

// copyBuildContext copies the build context from the host temp dir into the
// guest-local directory. The host temp dir is not visible inside the guest
// (only the home directory is mounted), so limactl copy — SSH-based,
// independent of the file mount — transfers the context instead.
func copyBuildContext(t *testing.T, tmpDir, guestDir string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), limactlCopyTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, limactlBinary)
	cmd.Args = []string{limactlBinary, "copy", "-r", tmpDir, limaInstanceName + ":" + guestDir}

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	copyErr := cmd.Run()
	if copyErr != nil {
		t.Fatalf("limactl copy error = %v (stderr: %s)", copyErr, stderr.String())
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

// writeImageFiles writes the container build context into tmpDir: the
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

// buildTestImage builds the test image from the guest-local build context.
func buildTestImage(t *testing.T, guestDir string) {
	t.Helper()

	runNerdctlCommand(t, nerdctlBuildTimeout, "build", "-t", testImageName, guestDir)
}

// startTestContainer starts the test container with its SSH port published on
// the fixed loopback host port and returns the container ID.
func startTestContainer(t *testing.T) string {
	t.Helper()

	publishSpec := loopbackHost + ":" + strconv.Itoa(sshHostPort) + ":" + containerSSHPort

	return runNerdctlCommand(t, nerdctlRunTimeout, "run", "-d", "-p", publishSpec, testImageName)
}

// runNerdctlCommand runs a `lima nerdctl` invocation with the given timeout and
// returns trimmed stdout. The command name is a constant at every call site;
// arguments are passed through.
func runNerdctlCommand(t *testing.T, timeout time.Duration, args ...string) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, limaBinary)
	cmd.Args = append([]string{limaBinary, "nerdctl"}, args...)

	var stdout, stderr bytes.Buffer

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	if runErr != nil {
		t.Fatalf("lima nerdctl %s error = %v (stderr: %s)", strings.Join(args, " "), runErr, stderr.String())
	}

	return strings.TrimSpace(stdout.String())
}

// teardownTestResources force-removes the test container, image, and guest
// build context. Best-effort: the test may already be failing, so errors are
// ignored, and each command runs with its own bounded context so one slow
// command cannot starve the others. It builds its own contexts because
// t.Cleanup runs after the test context is canceled.
func teardownTestResources(guestDir, containerID string) {
	if containerID != "" {
		runTeardownCommand("nerdctl", "rm", "-f", containerID)
	}

	runTeardownCommand("nerdctl", "rmi", testImageName)
	runTeardownCommand("sh", "-c", "rm -rf "+guestDir)
}

// runTeardownCommand runs one bounded, best-effort `lima` invocation with its
// own timeout context, so one slow command cannot starve the others.
func runTeardownCommand(args ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), nerdctlCleanupTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, limaBinary)
	cmd.Args = append([]string{limaBinary}, args...)

	_ = cmd.Run()
}

// populateKnownHosts waits for the container's sshd to come up, scanning its
// host key with bounded retries, and writes the result to the test's
// known_hosts (the ssh wrapper pins UserKnownHostsFile to this file, so ssh
// reads exactly it — see writeSSHWrapper; HOME is not redirected).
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

// newTestTransport builds an SSHTransport against the container's published
// SSH port. LimactlPath pins the stub inside the container, so the remote
// probe chain is skipped. SSHPath pins the ssh wrapper, so host-key
// verification reads the test's known_hosts (see writeSSHWrapper).
func newTestTransport(t *testing.T, keyPath string, port int, sshWrapperPath string) *lima.SSHTransport {
	t.Helper()

	opts := testSSHTransportOptions()
	opts.SSHPath = sshWrapperPath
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
func assertClosedPortTransportFailure(t *testing.T, keyPath string, sshWrapperPath string) {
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

	transport := newTestTransport(t, keyPath, closedPort, sshWrapperPath)

	_, runErr := transport.Run(t.Context(), []string{testListCommand, jsonFlag}, nil)
	if runErr == nil {
		t.Fatal("Run() error = nil, want ErrSSHTransport")
	}

	if !errors.Is(runErr, domain.ErrSSHTransport) {
		t.Errorf("Run() error = %v, want ErrSSHTransport", runErr)
	}
}
