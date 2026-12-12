package lima_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

func TestSSHQuote(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: "''"},
		{name: "space", in: "a b", want: "'a b'"},
		{name: "single quote", in: "it's", want: `'it'\''s'`},
		{name: "multiple single quotes", in: "a'b'c", want: `'a'\''b'\''c'`},
		{name: "dollar expansion", in: "$HOME", want: "'$HOME'"},
		{name: "double quote", in: `a"b`, want: `'a"b'`},
		{name: "newline", in: "a\nb", want: "'a\nb'"},
		{name: "semicolon", in: "; rm -rf /", want: "'; rm -rf /'"},
		{name: "command substitution", in: "$(x)", want: "'$(x)'"},
		{name: "backticks", in: "`x`", want: "'`x`'"},
		{name: "glob", in: "a*b", want: "'a*b'"},
		{name: "pipe", in: "a|b", want: "'a|b'"},
		{name: "ampersand", in: "a&b", want: "'a&b'"},
		{name: "backslash", in: `a\b`, want: `'a\b'`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := lima.SSHQuote(test.in)
			if got != test.want {
				t.Errorf("SSHQuote(%q) = %q, want %q", test.in, got, test.want)
			}
		})
	}
}

func TestNewSSHTransportTarget(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name    string
		user    string
		target  string
		want    string
		wantErr error
	}{
		{name: "plain host", user: "", target: testRemoteHost, want: testRemoteHost, wantErr: nil},
		{name: "user prepended", user: "u", target: testRemoteHost, want: "u@" + testRemoteHost, wantErr: nil},
		{
			name:    "user conflicts with user@host target",
			user:    "u",
			target:  "u2@" + testRemoteHost,
			want:    "",
			wantErr: lima.ErrSSHUserTargetConflict,
		},
		{name: "empty target", user: "", target: "", want: "", wantErr: lima.ErrSSHTargetRequired},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			opts := testSSHTransportOptions()
			opts.User = test.user
			opts.Target = test.target

			transport, err := lima.NewSSHTransport(opts)

			if test.wantErr != nil {
				if err == nil {
					t.Fatalf("NewSSHTransport() error = nil, want %v", test.wantErr)
				}

				if !errors.Is(err, test.wantErr) {
					t.Errorf("NewSSHTransport() error = %v, want %v", err, test.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("NewSSHTransport() error = %v", err)
			}

			if got := lima.SSHTransportTarget(transport); got != test.want {
				t.Errorf("target = %q, want %q", got, test.want)
			}
		})
	}
}

func TestNewSSHTransportUserConflictMessage(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	opts := testSSHTransportOptions()
	opts.User = "alice"
	opts.Target = "bob@" + testRemoteHost

	_, err := lima.NewSSHTransport(opts)
	if err == nil {
		t.Fatal("NewSSHTransport() error = nil, want conflict error")
	}

	if !errors.Is(err, lima.ErrSSHUserTargetConflict) {
		t.Errorf("NewSSHTransport() error = %v, want ErrSSHUserTargetConflict", err)
	}

	for _, want := range []string{"alice", "bob@" + testRemoteHost} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("NewSSHTransport() error = %q, want it to contain %q", err.Error(), want)
		}
	}
}

func TestNewSSHTransportDefaults(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	opts := testSSHTransportOptions()
	opts.Target = testRemoteHost

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	if got := lima.SSHTransportSSHPath(transport); got != "ssh" {
		t.Errorf("sshPath = %q, want %q", got, "ssh")
	}

	if got := lima.SSHTransportWaitDelay(transport); got != lima.LimactlWaitDelay {
		t.Errorf("waitDelay = %v, want %v", got, lima.LimactlWaitDelay)
	}
}

func TestNewSSHTransportExplicitSSHPath(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	opts := testSSHTransportOptions()
	opts.Target = testRemoteHost
	opts.SSHPath = "/opt/custom/bin/ssh"
	opts.WaitDelay = 5 * time.Second

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	if got := lima.SSHTransportSSHPath(transport); got != "/opt/custom/bin/ssh" {
		t.Errorf("sshPath = %q, want %q", got, "/opt/custom/bin/ssh")
	}

	if got := lima.SSHTransportWaitDelay(transport); got != 5*time.Second {
		t.Errorf("waitDelay = %v, want %v", got, 5*time.Second)
	}
}

// ── SSHTransport.Run (exec, discovery, error classification) ────────────────

// createFakeSSH creates a fake ssh binary in tmpDir that records every
// invocation's argv (one element per line, appended) to ssh-calls.log, then
// runs the given dispatch body. The dispatch body sees the full remote
// command in $REMOTE (the last argv element) and all arguments in "$@".
func createFakeSSH(t *testing.T, tmpDir, dispatch string) (string, string) {
	t.Helper()

	record := filepath.Join(tmpDir, "ssh-calls.log")

	script := fmt.Sprintf(
		"printf '%%s\\n' \"$@\" >> %s\n"+
			"for LAST in \"$@\"; do :; done\n"+
			"REMOTE=\"$LAST\"\n"+
			"%s\n",
		strconv.Quote(record), dispatch)

	return helpers.CreateFakeScriptCommand(t, tmpDir, "ssh", script), record
}

// sshCallLines reads the recorded ssh argv lines, one per recorded argument.
func sshCallLines(t *testing.T, record string) []string {
	t.Helper()

	content, err := os.ReadFile(filepath.Clean(record))
	if err != nil {
		t.Fatalf("failed to read ssh record file %q: %v", record, err)
	}

	trimmed := strings.TrimSuffix(string(content), "\n")
	if trimmed == "" {
		return nil
	}

	return strings.Split(trimmed, "\n")
}

// testSSHTransport builds an SSHTransport over the fake ssh at fakeSSH with
// the remote limactl override fixed (no discovery) by default.
func testSSHTransport(t *testing.T, fakeSSH string, mutate func(*lima.SSHTransportOptions)) *lima.SSHTransport {
	t.Helper()

	opts := testSSHTransportOptions()
	opts.SSHPath = fakeSSH
	opts.Target = testSSHTarget
	opts.LimactlPath = testRemoteLimactlPath
	opts.Home = testRemoteHome
	opts.WaitDelay = time.Second

	if mutate != nil {
		mutate(&opts)
	}

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	return transport
}

func TestSSHTransportRunCommandConstruction(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeSSH, record := createFakeSSH(t, tmpDir, "echo \"list-output\"\n")

	transport := testSSHTransport(t, fakeSSH, nil)

	out, err := transport.Run(t.Context(), []string{"list", "--json"}, nil)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	if out != testListOutput+"\n" {
		t.Errorf("Run output = %q, want %q", out, testListOutput+"\n")
	}

	wantRemoteCmd := "env 'LIMA_HOME=" + testRemoteHome + "' '" + testRemoteLimactlPath + "' 'list' '--json'"
	want := []string{"-o", testSSHBatchMode, testSSHTarget, wantRemoteCmd}

	got := sshCallLines(t, record)
	if !slices.Equal(got, want) {
		t.Errorf("recorded argv = %q, want %q", got, want)
	}
}

func TestSSHTransportRunPortIdentityUser(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeSSH, record := createFakeSSH(t, tmpDir, "echo \"list-output\"\n")

	transport := testSSHTransport(t, fakeSSH, func(opts *lima.SSHTransportOptions) {
		// Plain host: a user@host Target would conflict with User.
		opts.Target = "example.com"
		opts.User = "deploy"
		opts.Port = 2222
		opts.IdentityFile = "/k"
	})

	_, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	wantRemoteCmd := "env 'LIMA_HOME=" + testRemoteHome + "' '" + testRemoteLimactlPath + "' 'list'"
	want := []string{
		"-o", testSSHBatchMode, "-p", "2222", "-i", "/k", "deploy@example.com", wantRemoteCmd,
	}

	got := sshCallLines(t, record)
	if !slices.Equal(got, want) {
		t.Errorf("recorded argv = %q, want %q", got, want)
	}
}

func TestSSHTransportRunEnvOrdering(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeSSH, record := createFakeSSH(t, tmpDir, "echo \"list-output\"\n")

	transport := testSSHTransport(t, fakeSSH, func(opts *lima.SSHTransportOptions) {
		opts.Home = "/h"
		opts.Environment = map[string]string{"B": "2", "A": "1"}
	})

	_, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	wantRemoteCmd := "env 'A=1' 'B=2' 'LIMA_HOME=/h' '" + testRemoteLimactlPath + "' 'list'"

	got := sshCallLines(t, record)
	if len(got) != 4 {
		t.Fatalf("recorded argv = %q, want 4 lines", got)
	}

	if got[3] != wantRemoteCmd {
		t.Errorf("remote command = %q, want %q", got[3], wantRemoteCmd)
	}
}

func TestSSHTransportRunQuotingSurvives(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeSSH, record := createFakeSSH(t, tmpDir, "echo \"list-output\"\n")

	transport := testSSHTransport(t, fakeSSH, func(opts *lima.SSHTransportOptions) {
		opts.Home = ""
	})

	_, err := transport.Run(t.Context(), []string{"a b", "it's", "$HOME"}, nil)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	wantRemoteCmd := "env '" + testRemoteLimactlPath + "' 'a b' 'it'\\''s' '$HOME'"

	got := sshCallLines(t, record)
	if len(got) != 4 {
		t.Fatalf("recorded argv = %q, want 4 lines", got)
	}

	if got[3] != wantRemoteCmd {
		t.Errorf("remote command = %q, want %q", got[3], wantRemoteCmd)
	}
}

func TestSSHTransportStdinForwarded(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeSSH, _ := createFakeSSH(t, tmpDir, "cat\n")

	transport := testSSHTransport(t, fakeSSH, nil)

	out, err := transport.Run(t.Context(), []string{testListCommand}, strings.NewReader("hello stdin"))
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	if out != "hello stdin" {
		t.Errorf("Run output = %q, want %q", out, "hello stdin")
	}
}

func TestSSHTransportDiscoveryChain(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Probe 1 (shell PATH) fails; probe 2 (Homebrew) finds limactl.
	fakeSSH, record := createFakeSSH(t, tmpDir,
		"case \"$REMOTE\" in\n"+
			"  *\"command -v limactl\"*) exit 1 ;;\n"+
			"  *\"test -x /opt/homebrew/bin/limactl\"*) echo \"/opt/homebrew/bin/limactl\" ;;\n"+
			"  *) echo \"list-output\" ;;\n"+
			"esac\n")

	opts := testSSHTransportOptions()
	opts.SSHPath = fakeSSH
	opts.Target = testSSHTarget
	opts.WaitDelay = time.Second

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	out, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	if out != testListOutput+"\n" {
		t.Errorf("Run output = %q, want %q", out, testListOutput+"\n")
	}

	probes := lima.RemoteLimactlProbesFunc()
	wantRemoteCmd := "env '" + testRemoteLimactlPath + "' 'list'"
	want := []string{
		"-o", testSSHBatchMode, testSSHTarget, probes[0],
		"-o", testSSHBatchMode, testSSHTarget, probes[1],
		"-o", testSSHBatchMode, testSSHTarget, wantRemoteCmd,
	}

	got := sshCallLines(t, record)
	if !slices.Equal(got, want) {
		t.Errorf("recorded argv = %q, want %q", got, want)
	}
}

func TestSSHTransportDiscoveryOverrideSkipsProbes(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeSSH, record := createFakeSSH(t, tmpDir, "echo \"list-output\"\n")

	transport := testSSHTransport(t, fakeSSH, nil)

	_, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	probes := lima.RemoteLimactlProbesFunc()

	for i, probe := range probes {
		if got := countRecordedCalls(t, record, probe); got != 0 {
			t.Errorf("probe %d recorded %d times, want 0 (override skips probes)", i, got)
		}
	}
}

func TestSSHTransportDiscoveryCached(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Probe 1 (shell PATH) succeeds on first contact.
	fakeSSH, record := createFakeSSH(t, tmpDir,
		"case \"$REMOTE\" in\n"+
			"  *\"command -v limactl\"*) echo \"/usr/bin/limactl\" ;;\n"+
			"  *) echo \"list-output\" ;;\n"+
			"esac\n")

	opts := testSSHTransportOptions()
	opts.SSHPath = fakeSSH
	opts.Target = testSSHTarget
	opts.WaitDelay = time.Second

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	_, err = transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("first Run error = %v", err)
	}

	_, err = transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("second Run error = %v", err)
	}

	probe := lima.RemoteLimactlProbesFunc()[0]

	if got := countRecordedCalls(t, record, probe); got != 1 {
		t.Errorf("probe recorded %d times after two Runs, want 1 (result cached)", got)
	}
}

func TestSSHTransportDiscoveryNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Every probe fails: limactl is nowhere on the remote host.
	fakeSSH, record := createFakeSSH(t, tmpDir, "exit 1\n")

	opts := testSSHTransportOptions()
	opts.SSHPath = fakeSSH
	opts.Target = testSSHTarget
	opts.WaitDelay = time.Second

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	_, err = transport.Run(t.Context(), []string{testListCommand}, nil)
	if err == nil {
		t.Fatal("Run error = nil, want ErrRemoteLimactlNotFound")
	}

	if !errors.Is(err, lima.ErrRemoteLimactlNotFound) {
		t.Errorf("Run error = %v, want ErrRemoteLimactlNotFound", err)
	}

	for _, want := range []string{testSSHTarget, "limactl_path"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Run error = %q, want it to contain %q", err.Error(), want)
		}
	}

	// Failures are not cached: a second Run retries the probe chain.
	_, err = transport.Run(t.Context(), []string{testListCommand}, nil)
	if err == nil {
		t.Fatal("second Run error = nil, want ErrRemoteLimactlNotFound")
	}

	probe := lima.RemoteLimactlProbesFunc()[0]

	if got := countRecordedCalls(t, record, probe); got != 2 {
		t.Errorf("probe recorded %d times after two Runs, want 2 (failures retried)", got)
	}
}

func TestSSHTransportDiscoveryBinaryNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// No limactl override: discovery runs, but the local ssh binary is
	// missing — the failure must surface directly, not as
	// ErrRemoteLimactlNotFound.
	opts := testSSHTransportOptions()
	opts.SSHPath = testMissingBinary
	opts.Target = testSSHTarget
	opts.WaitDelay = time.Second

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	_, err = transport.Run(t.Context(), []string{testListCommand}, nil)
	if err == nil {
		t.Fatal("Run error = nil, want PATH lookup failure")
	}

	if errors.Is(err, lima.ErrRemoteLimactlNotFound) {
		t.Errorf("Run error = %v, want direct ssh PATH failure (not masked as limactl-not-found)", err)
	}

	if !strings.Contains(err.Error(), "ssh binary not found in PATH") {
		t.Errorf("Run error = %v, want 'ssh binary not found in PATH'", err)
	}
}

func TestSSHTransportDiscoveryTransportAbort(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// ssh itself fails (exit 255): discovery aborts immediately.
	fakeSSH, record := createFakeSSH(t, tmpDir, "exit 255\n")

	opts := testSSHTransportOptions()
	opts.SSHPath = fakeSSH
	opts.Target = testSSHTarget
	opts.WaitDelay = time.Second

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	_, err = transport.Run(t.Context(), []string{testListCommand}, nil)
	if err == nil {
		t.Fatal("Run error = nil, want ErrSSHTransport")
	}

	if !errors.Is(err, lima.ErrSSHTransport) {
		t.Errorf("Run error = %v, want ErrSSHTransport", err)
	}

	// The transport-level failure aborts the probe chain: probe 2 never runs.
	probe2 := lima.RemoteLimactlProbesFunc()[1]

	if got := countRecordedCalls(t, record, probe2); got != 0 {
		t.Errorf("probe 2 recorded %d times, want 0 (chain aborted)", got)
	}
}

func TestSSHTransportError255(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeSSH, _ := createFakeSSH(t, tmpDir,
		"echo \"ssh: connect to host ci.example.com port 22: Connection refused\" >&2\n"+
			"exit 255\n")

	transport := testSSHTransport(t, fakeSSH, nil)

	_, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err == nil {
		t.Fatal("Run error = nil, want ErrSSHTransport")
	}

	if !errors.Is(err, lima.ErrSSHTransport) {
		t.Errorf("Run error = %v, want ErrSSHTransport", err)
	}
}

func TestSSHTransportErrorPassthrough(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeSSH, _ := createFakeSSH(t, tmpDir,
		"echo \"something went wrong\" >&2\n"+
			"exit 3\n")

	transport := testSSHTransport(t, fakeSSH, nil)

	_, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err == nil {
		t.Fatal("Run error = nil, want command failure")
	}

	if errors.Is(err, lima.ErrSSHTransport) {
		t.Errorf("Run error = %v, want plain pass-through (exit 1-254, no pattern)", err)
	}

	for _, want := range []string{"ssh", testSSHTarget, "exit status 3"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Run error = %q, want it to contain %q", err.Error(), want)
		}
	}
}

func TestSSHTransportErrorPattern(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeSSH, _ := createFakeSSH(t, tmpDir,
		"echo \"Permission denied (publickey)\" >&2\n"+
			"exit 1\n")

	transport := testSSHTransport(t, fakeSSH, nil)

	_, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err == nil {
		t.Fatal("Run error = nil, want ErrSSHTransport")
	}

	if !errors.Is(err, lima.ErrSSHTransport) {
		t.Errorf("Run error = %v, want ErrSSHTransport (pattern wins over exit code)", err)
	}
}

func TestSSHTransportBinaryNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	opts := testSSHTransportOptions()
	opts.SSHPath = testMissingBinary
	opts.Target = testSSHTarget
	opts.LimactlPath = testRemoteLimactlPath
	opts.WaitDelay = time.Second

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	_, err = transport.Run(t.Context(), []string{testListCommand}, nil)
	if err == nil {
		t.Fatal("Run error = nil, want PATH lookup failure")
	}

	if !strings.Contains(err.Error(), "ssh binary not found in PATH") {
		t.Errorf("Run error = %v, want 'ssh binary not found in PATH'", err)
	}
}

func TestSSHTransportWorldWritable(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeSSH, _ := createFakeSSH(t, tmpDir, "echo \"list-output\"\n")

	// Intentional world-writable perm: this test verifies that the SSH
	// transport rejects world-writable binaries (ErrWorldWritableBinary). The
	// perm is the test's subject, and gosec's file-permission rule targets
	// production code.
	chmodErr := os.Chmod(fakeSSH, testWorldWritableFilePerm) // #nosec G302
	if chmodErr != nil {
		t.Fatalf("failed to chmod fake ssh: %v", chmodErr)
	}

	opts := testSSHTransportOptions()
	opts.SSHPath = fakeSSH
	opts.Target = testSSHTarget
	opts.LimactlPath = testRemoteLimactlPath
	opts.WaitDelay = time.Second

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	_, err = transport.Run(t.Context(), []string{testListCommand}, nil)
	if !errors.Is(err, lima.ErrWorldWritableBinary) {
		t.Errorf("Run error = %v, want ErrWorldWritableBinary", err)
	}
}

// TestSSHTransportRun_MiseShim verifies the SSH transport's shim detection:
// an ssh resolved through a real shim symlink (named ssh → mise dispatcher)
// triggers the dispatch warning exactly once, like the local transport. The
// dispatcher is a shell script, so argv[0] is not observable from it (the
// kernel replaces argv for shebang scripts); the warning emission is this
// transport's proof that the detection mechanism is wired into runRemote.
func TestSSHTransportRun_MiseShim(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	dispatcher := helpers.CreateFakeScriptCommand(t, tmpDir, testShimDispatcherName,
		"echo "+testShimDispatchOutput+"\n")

	fakeSSH := filepath.Join(tmpDir, testSSHBinary)

	symErr := os.Symlink(dispatcher, fakeSSH)
	if symErr != nil {
		t.Fatalf("failed to create ssh shim symlink: %v", symErr)
	}

	opts := testSSHTransportOptions()
	opts.SSHPath = fakeSSH
	opts.Target = testSSHTarget
	opts.LimactlPath = testRemoteLimactlPath
	opts.WaitDelay = time.Second

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	logged := captureLogOutput(t)

	out, err := transport.Run(t.Context(), []string{testListCommand}, nil)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	if out != testShimDispatchOutput+"\n" {
		t.Errorf("Run output = %q, want %q", out, testShimDispatchOutput+"\n")
	}

	if got := strings.Count(logged.String(), testShimWarningFragment); got != 1 {
		t.Errorf("shim warning count = %d, want 1 (emitted once per transport instance); captured log: %q",
			got, logged.String())
	}
}

func TestControllerViaSSHVersionCheck(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeSSH, record := createFakeSSH(t, tmpDir,
		"case \"$REMOTE\" in\n"+
			"  *\"--version\"*) echo \"Limactl version 2.3.0\" ;;\n"+
			"  *) echo \"list-output\" ;;\n"+
			"esac\n")

	sshTransport := testSSHTransport(t, fakeSSH, nil)

	opts := testControllerOptions()
	opts.Transport = sshTransport
	opts.WaitDelay = time.Second
	opts.MinVersion = testParsedMinVersion()
	opts.MaxVersion = mustParseVersion(lima.MaxTestedLimactlVersion)

	controller := lima.NewController(opts)

	out, err := controller.Run(t.Context(), testListCommand)
	if err != nil {
		t.Fatalf("Run error = %v", err)
	}

	if out != testListOutput+"\n" {
		t.Errorf("Run output = %q, want %q", out, testListOutput+"\n")
	}

	lines := sshCallLines(t, record)

	versionIdx := slices.IndexFunc(lines, func(line string) bool {
		return strings.Contains(line, "--version")
	})
	listIdx := slices.IndexFunc(lines, func(line string) bool {
		return strings.Contains(line, "'"+testListCommand+"'")
	})

	if versionIdx < 0 {
		t.Errorf("recorded argv = %q, want a --version probe", lines)
	}

	if listIdx < 0 {
		t.Errorf("recorded argv = %q, want the list command", lines)
	}

	if versionIdx >= 0 && listIdx >= 0 && versionIdx > listIdx {
		t.Errorf("version probe (line %d) ran after the list command (line %d), want before",
			versionIdx, listIdx)
	}
}

func TestControllerViaSSHVersionTooOld(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeSSH, _ := createFakeSSH(t, tmpDir,
		"case \"$REMOTE\" in\n"+
			"  *\"--version\"*) echo \"Limactl version 2.0.0\" ;;\n"+
			"  *) echo \"list-output\" ;;\n"+
			"esac\n")

	sshTransport := testSSHTransport(t, fakeSSH, nil)

	opts := testControllerOptions()
	opts.Transport = sshTransport
	opts.WaitDelay = time.Second
	opts.MinVersion = testParsedMinVersion()
	opts.MaxVersion = mustParseVersion(lima.MaxTestedLimactlVersion)

	controller := lima.NewController(opts)

	_, err := controller.Run(t.Context(), testListCommand)
	if err == nil {
		t.Fatal("Run error = nil, want version failure")
	}

	if !errors.Is(err, lima.ErrUnsupportedLimactlVersion) {
		t.Errorf("Run error = %v, want ErrUnsupportedLimactlVersion", err)
	}
}
