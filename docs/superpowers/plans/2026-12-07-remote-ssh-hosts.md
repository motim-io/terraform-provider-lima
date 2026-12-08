# Implementation Plan: Multi-host Lima over SSH (remote hosts)

**Spec:** `docs/superpowers/specs/2026-12-07-remote-ssh-hosts-design.md` (approved, commit `f5151a6`)
**Branch:** `master` (no remote). One commit per task, conventional commits.

## Conventions (from AGENTS.md — binding for every task)

- TDD: failing test first, then implementation. Unit tests use fakes only (no real Lima/SSH).
- Test layout: `internal/lima` tests are external (`package lima_test`, using exported API + `export_test.go` aliases); `internal/provider` tests are `package provider_test`.
- Every test: `helpers.SkipTestUnit(t)` first (unit files), `t.Parallel()` where the file's existing tests do.
- No `//nolint:`. `make lint` must pass. Coverage target: 100% combined — every new branch needs a test.
- Verify after each task: `make test_unit` green (and `make lint` before the final commit of each phase).
- Never write to `~/.lima`, never import Lima's Go packages, never call `ssh`/`limactl` outside `internal/lima`.

## Decision log (locked — do not re-decide)

| Topic | Decision |
| --- | --- |
| Model | Single provider; `hosts` map attribute (framework has no named blocks); per-resource `host` attribute default `"local"`. |
| `local` | Implicit + reserved name; default for `host`; declaring `hosts.local` is a validation error. |
| Transport | `Transport` interface beneath the Controller; `LocalTransport` (today's behavior) + `SSHTransport`. Controller keeps argv building, version parsing, error mapping. |
| Version check | Lazy, once per Controller (all hosts, local + remote), on first contact, success cached, failure retried next contact. `CheckVersion` semantics unchanged; shared `validateLimactlVersion` helper. |
| Remote discovery | Probe chain `command -v limactl` → `/opt/homebrew/bin/limactl` → `/usr/local/bin/limactl`, or `limactl_path` override; cached on success only. |
| SSH security | User's ssh config + `-o BatchMode=yes`; minimal fields (`host`, `user`, `port`, `identity_file`); no provider-managed identities. |
| IDs | `<host>/<name>` for ALL hosts incl. `local` (single parse rule). Snapshot: import `<host>/<instance>/<tag>` (exactly 3 parts); state ID `<host>/<snapshot-id>`. Changing `host` = RequiresReplace. |
| Errors | `ErrSSHTransport` sentinel for ssh exit 255 or known ssh-level stderr patterns; remote limactl exit codes 1–254 pass through as `CommandError`. Redaction/sanitization unchanged. |
| Registry | `Client.ForHost(name)`; `ServiceFactory func(FactoryInput) (*Client, error)`; one `lima.Service` per host (own KeyedLock by construction). |
| Free break | Provider unpublished → host-qualified IDs need no state migration. |

## File map

**New:**
- `internal/lima/transport.go` — `Transport` interface, `LocalTransport`
- `internal/lima/ssh_transport.go` — `SSHTransport`, `sshQuote`, discovery, error classification
- `internal/lima/transport_test.go`, `internal/lima/ssh_transport_test.go`
- `internal/provider/hostid.go` — ID qualification/parsing helpers
- `internal/provider/data_source_hosts.go` — `lima_hosts` data source
- `examples/multi-host/main.tf`

**Modified:**
- `internal/lima/limactl.go` — Controller delegation, `validateLimactlVersion`, `verifyBinarySafeNamed`
- `internal/lima/service.go` — `NewDefaultServiceOptions.Transport`
- `internal/lima/errors.go` — `ErrSSHTransport`, `ErrRemoteLimactlNotFound`
- `internal/lima/export_test.go` — test aliases
- `internal/helpers/test.go` — `CreateFakeScriptCommand`
- `internal/provider/{provider,client,constants,errors,model}.go`
- `internal/provider/resource_{instance,disk,network,snapshot}.go`
- `internal/provider/data_source_{host,instances,disks,networks}.go`
- `internal/provider/fakes_test.go` + affected `*_test.go`
- `main.go`, `README.md`, `templates/index.md.tmpl`, `ROADMAP.md`, `docs/` (generated)

---

# Phase 1 — Transport layer (`internal/lima`)

### Task 1: Refactors — `validateLimactlVersion` + `verifyBinarySafeNamed`

Pure refactors, no behavior change. Existing suite is the test.

**Files:**
- Modify: `internal/lima/limactl.go`

**Steps:**

1. Extract the version comparison out of `Controller.CheckVersion` (limactl.go:98–118):

```go
// validateLimactlVersion checks an installed version against [min, max].
// Returns a warning string when installed > max (empty otherwise) and an
// error when installed < min.
func validateLimactlVersion(installed abi.GoVersion, min, max interfaces.Version) (string, error) {
	if installed.LessThan(min) {
		return "", unsupportedLimactlVersionError(installed.Original(), min.Original())
	}

	if installed.GreaterThan(max) {
		warn := fmt.Sprintf(
			"Limactl version %s exceeds the maximum tested version %s; "+
				"compatibility is unverified",
			installed.Original(), max.Original())

		return warn, nil
	}

	return "", nil
}
```

`CheckVersion` becomes: `Version(ctx)` → `parseVersionOutput` (unchanged) → `validateLimactlVersion(installed, l.MinVersion, l.MaxVersion)`. Identical messages/behavior.

2. Parameterize the binary name in `verifyBinarySafe`:

```go
func verifyBinarySafe(path string) (string, error) {
	return verifyBinarySafeNamed(path, "limactl")
}

func verifyBinarySafeNamed(path, name string) (string, error) {
	// ... existing body, but the two "not found" messages become:
	//   fmt.Errorf("%s binary %q not found: %w", name, path, err)
	//   fmt.Errorf("%s binary %q (symlink target) not found: %w", name, resolved, err)
}
```

For `name == "limactl"` the messages are byte-identical to today, so existing tests pass. (`ErrWorldWritableBinary`'s message stays as-is.)

3. Run: `make test_unit` → all green (no new tests needed; coverage unchanged).
4. Commit: `refactor(lima): extract validateLimactlVersion and verifyBinarySafeNamed`

---

### Task 2: `Transport` interface + `LocalTransport` + Controller delegation + lazy version check

**Files:**
- Create: `internal/lima/transport.go`
- Modify: `internal/lima/limactl.go`, `internal/lima/export_test.go`
- Test: `internal/lima/transport_test.go`

**Design notes (locked):**
- `Transport` has exactly one method — `Run`. Version check and (for SSH) discovery are lazy internals of the layers below; nothing else calls them.
- Controller gains `Transport Transport` and `ready *readyState` (pointer → shared across value copies; Controller struct itself stays lock-free so value receivers and `go vet` copylocks are safe).
- Zero-value Controllers (`lima.Controller{Path: ...}` — used all over existing unit tests) get `ready == nil` → **no version check**, and `run()` builds a fallback `LocalTransport` per call → today's behavior exactly, zero test churn.
- Controllers built via `NewController` get `ready = &readyState{}` → version check active (skipped when `MinVersion`/`MaxVersion` are nil). Only acc tests and `NewDefaultServiceWith` use `NewController` with versions; real `limactl` answers `--version`, so nothing breaks.
- Re-entrancy is impossible: `checkVersionOnce` calls `transport.Run` (the transport method), never `Controller.run`.

**Steps:**

1. **Write failing tests** in `internal/lima/transport_test.go` (`package lima_test`):

- `TestLocalTransportRun` — fake limactl via `helpers.CreateFakeCommand` (existing helper): stdout passthrough, stdin forwarding (`RunWithStdin` shape via `Transport.RunWithStdin`? — no: `Run` only; test stdin through `Controller.RunWithStdin`), exit-code error is `*lima.CommandError`-shaped (message contains binary + exit status).
- `TestLocalTransportBinaryNotFound` — `Path: "definitely-not-a-real-binary-xyz"` → error contains "not found in PATH".
- `TestLocalTransportWorldWritable` — reuse the existing world-writable fake pattern from `limactl_test.go` → `errors.Is(err, lima.ErrWorldWritableBinary)` (export alias if not already).
- `TestControllerVersionCheckOnce` — `lima.NewController(lima.ControllerOptions{Path: fake, VersionParser: ..., MinVersion: parsed("2.2.1"), MaxVersion: parsed("2.3.0")})` where fake records call count (use the recording helper from Task 4 if already available, else a counter-file script): first `Run(ctx, "list")` triggers exactly one `--version` probe before the real command; second `Run` triggers none (counter proves it).
- `TestControllerVersionCheckTooOld` — fake answers `--version` with `Limactl version 2.0.0` → first `Run` fails, `errors.Is(err, lima.ErrUnsupportedLimactlVersion)`.
- `TestControllerVersionCheckFailureNotCached` — stateful fake (use `helpers.CreateStatefulFakeCommand`): first `--version` fails, second succeeds → first `Run` errors, second `Run` succeeds (failure not cached).
- `TestControllerVersionCheckSkippedWithoutVersions` — `NewController` without Min/Max → no `--version` probe at all (recording fake shows only the real command).
- `TestControllerZeroValueNoVersionCheck` — `lima.Controller{Path: fake}` value (no ready state) → `Run` works with a fake that does NOT answer `--version` (proves legacy path untouched).

Version parsing in tests: `abi.VersionFactory{GoVersion: abi.GoVersion{}}` then `.Parse("2.2.1")` (pattern from `newDefaultController`, service.go:217–219).

2. **Run tests → FAIL** (Transport doesn't exist yet): `TF_TEST_TARGET=unit go test ./internal/lima/ -run 'TestLocalTransport|TestControllerVersion|TestControllerZeroValue' -v`

3. **Implement** `internal/lima/transport.go`:

```go
// Transport executes a logical limactl command on a host. Implementations
// handle their own host prerequisites (remote limactl discovery) lazily.
// Only the Controller and its ConfigRouter use transports; resources never
// build command lines.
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

// Run implements Transport.
func (t *LocalTransport) Run(ctx context.Context, args []string, stdin io.Reader) (string, error) {
	// Move the body of today's Controller.run (limactl.go:135–181) here
	// verbatim, with these substitutions:
	//   l.Path → t.Path (LookPath + verifyBinarySafeNamed(path, "limactl"))
	//   l.Home/l.Environment/l.WaitDelay → t.*
	//   buildCommandError(ctx, t.Path, args, ...)  // Binary stays the
	//     configured path, matching today's error text
}
```

4. **Modify `limactl.go`:**
- Add fields to `Controller`: `Transport Transport` and `ready *readyState`.
- Add:

```go
// readyState guards the lazy one-time limactl version check. Held by pointer
// so value copies of Controller share it; the Controller struct itself stays
// lock-free.
type readyState struct {
	mu      sync.Mutex
	checked bool
}
```

- `NewController`: set `ready: &readyState{}`; then `if opts.Transport != nil { c.Transport = opts.Transport } else { c.Transport = NewLocalTransport(LocalTransportOptions{Path: opts.Path, Home: opts.Home, Environment: opts.Environment, WaitDelay: opts.WaitDelay}) }`. Add `Transport Transport` to `ControllerOptions`.
- Replace `Controller.run` body:

```go
func (l Controller) run(ctx context.Context, args []string, stdin io.Reader) (string, error) {
	transport := l.Transport
	if transport == nil {
		// Zero-value Controllers (common in tests) keep the historical
		// local-only behavior: build a transport from Controller config on
		// every call, with no version check.
		transport = NewLocalTransport(LocalTransportOptions{
			Path:        l.Path,
			Home:        l.Home,
			Environment: l.Environment,
			WaitDelay:   l.WaitDelay,
		})
	}

	if err := l.checkVersionOnce(ctx, transport); err != nil {
		return "", err
	}

	return transport.Run(ctx, args, stdin)
}

// checkVersionOnce runs the limactl version check on first contact, once per
// Controller, caching success. Failures are not cached: a temporarily
// unreachable limactl is retried on the next operation. This is the version
// check's first production caller (operator decision: local AND remote hosts).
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

	return err
}
```

- Delete the old `execLimactl` helper only if `LocalTransport` doesn't reuse it — it does reuse it (`execLimactl(ctx, resolvedPath, args)`); keep.
- `export_test.go`: add `var ErrWorldWritableBinary` alias if missing (check first), and nothing else for this task.

5. **Run → PASS:** `make test_unit` (full suite — this is the critical regression gate: every existing unit test must stay green).
6. Commit: `feat(lima): Transport abstraction with LocalTransport and lazy per-host version check`

---

### Task 3: `SSHTransport` — construction, quoting, remote command assembly (pure logic)

**Files:**
- Create: `internal/lima/ssh_transport.go`
- Modify: `internal/lima/export_test.go`
- Test: `internal/lima/ssh_transport_test.go`

**Steps:**

1. **Write failing tests** (`package lima_test`):

- `TestSSHQuote` — table: `""` → `''`; `"a b"` → `'a b'`; `"it's"` → `'it'\''s'`; `"a'b'c"` → `'a'\''b'\''c'`; `"$HOME"` → `'$HOME'` (no expansion); `"a\"b"` → `'a"b'`; `"a\nb"` → literal newline inside quotes; `"; rm -rf /"` → `'; rm -rf /'`; `"$(x)"` → `'$(x)'`; backticks, `*`, `|`, `&`, `\\` likewise. Assert exact output.
- `TestNewSSHTransportTarget` — `Target: "host"` → resolved target `host`; `User: "u", Target: "host"` → `u@host`; `User: "u", Target: "u2@host"` → error mentioning both values (conflict); `Target: ""` → error. (Inspect via an exported-for-test accessor or via the recorded argv in Task 4 — preferred: add `export_test.go` alias `SSHTransportTarget = func(t *SSHTransport) string { return t.target }`? Simpler: Task 4's recording fake asserts the argv. For THIS task, keep target resolution observable via a small exported test helper in `export_test.go`.)
- `TestNewSSHTransportDefaults` — `SSHPath: ""` → ssh path defaults to `"ssh"`; `WaitDelay: 0` → defaults to the package's limactl wait-delay constant (alias via export_test.go).
- `TestSSHTransportBuildRemoteCommand` — needs a transport with a resolved `limactlPath`; construct via `NewSSHTransport(...LimactlPath: "/opt/homebrew/bin/limactl"...)` and call an exported-for-test wrapper, OR (preferred) fold these assertions into Task 4's recording-fake tests. Decision: **fold into Task 4** — this task only ships construction + target + defaults + sshQuote.

2. **Run → FAIL.**

3. **Implement** `internal/lima/ssh_transport.go`:

```go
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

	mu          sync.Mutex
	limactlPath string // override or discovered remote limactl path
}

// NewSSHTransport creates an SSHTransport from options.
func NewSSHTransport(opts SSHTransportOptions) (*SSHTransport, error) {
	if opts.Target == "" {
		return nil, errors.New("ssh transport: target is required")
	}

	target := opts.Target

	if opts.User != "" {
		if strings.Contains(target, "@") {
			return nil, fmt.Errorf(
				"ssh transport: cannot set both user %q and user@host target %q",
				opts.User, target)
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
```

Constants in `consts.go`: `defaultSSHBinary = "ssh"`.

`sshQuote` (unexported; unit-tested via an `export_test.go` alias `SSHQuote = sshQuote`):

```go
// sshQuote quotes s for a POSIX shell: single quotes wrap the value and each
// embedded single quote becomes '\''. Used for every part of the remote
// command so spaces and metacharacters survive the remote shell.
func sshQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
```

4. **Run → PASS** (construction/quoting tests). Commit: `feat(lima): SSHTransport construction, target resolution, and shell quoting`

---

### Task 4: `SSHTransport.Run` — exec, discovery, error classification

**Files:**
- Modify: `internal/lima/ssh_transport.go`, `internal/lima/errors.go`, `internal/helpers/test.go`
- Test: `internal/lima/ssh_transport_test.go`

**Design notes (locked):**
- New helper `helpers.CreateFakeScriptCommand(t, tmpDir, binaryName, script string) string` — writes a raw `#!/bin/sh` script (prepending the shebang if absent), `fakeCommandPerm`, `t.Helper()`, same `t.Fatalf`-in-helper coverage-comment pattern as its siblings. Used whenever positional matching or stdout-only fakes aren't enough (argv recording, stderr control, exit codes).
- Recording pattern used throughout: script does `printf '%s\n' "$@" > <record-file>` (record file path baked into the script via `fmt.Sprintf`), test reads the file and asserts argv.
- Error classification: ssh exit **255** OR stderr (case-insensitive) containing one of: `permission denied`, `host key verification failed`, `connection refused`, `connection timed out`, `no route to host`, `could not resolve hostname` → wrap with `ErrSSHTransport` (`fmt.Errorf("%w: %w", ErrSSHTransport, err)`). Exit codes 1–254 without patterns → plain `CommandError` pass-through.
- Discovery probes (function returning the slice — repo style avoids package-level mutable globals):
  1. `command -v limactl 2>/dev/null`
  2. `test -x /opt/homebrew/bin/limactl && echo /opt/homebrew/bin/limactl`
  3. `test -x /usr/local/bin/limactl && echo /usr/local/bin/limactl`
  Probe failure that is NOT transport-level (e.g. exit 1 from `test -x`) → next probe. Transport-level (255/patterns) → abort discovery immediately. Empty/whitespace output → next probe. All fail → `ErrRemoteLimactlNotFound` wrapped with the target and the actionable "set limactl_path for this host in the provider configuration" message. Success cached under `mu`; failures retried on next contact.
- `CommandError` for ssh: `Binary: "ssh"`, `Args: ["-o", "BatchMode=yes", (-p N), (-i F), target, remoteCmd]` (redaction applies as usual). `Error()` therefore reads `ssh -o BatchMode=yes ci@example.com 'env ...': exit status N: ...`.

**Steps:**

1. **Write failing tests** — fake ssh = `CreateFakeScriptCommand(t, tmpDir, "ssh", script)`; transport built with `NewSSHTransport(SSHTransportOptions{SSHPath: fakeSSH, Target: "ci@example.com", LimactlPath: "/opt/homebrew/bin/limactl", Home: "/home/ci/.lima", WaitDelay: time.Second})` (override path → no discovery for most tests):

- `TestSSHTransportRunCommandConstruction` — fake records argv + echoes canned stdout. Assert: argv is `[-o, BatchMode=yes, ci@example.com, <remoteCmd>]`; `<remoteCmd>` == `env 'LIMA_HOME=/home/ci/.lima' '/opt/homebrew/bin/limactl' 'list' '--json'` (exact string); stdout passthrough.
- `TestSSHTransportRunPortIdentityUser` — `Port: 2222, IdentityFile: "/k", User: "deploy"` → argv contains `-p 2222`, `-i /k`, target `deploy@ci@example.com`.
- `TestSSHTransportRunEnvOrdering` — `Environment: {"B": "2", "A": "1"}` + Home → assignments sorted: `env 'A=1' 'B=2' 'LIMA_HOME=...' ...` (sortedMap determinism).
- `TestSSHTransportRunQuotingSurvives` — args include `"a b"`, `"it's"`, `"$HOME"` → recorded remoteCmd contains `'a b'`, `'it'\''s'`, `'$HOME'`.
- `TestSSHTransportStdinForwarded` — fake reads stdin (`cat > file`) and echoes content back → stdout equals input.
- `TestSSHTransportDiscoveryChain` — no override; fake branches on remoteCmd content: `command -v` probe → empty + exit 1; homebrew probe → `/opt/homebrew/bin/limactl`. First `Run` succeeds; recorded argv shows both probes then the real command using the discovered path.
- `TestSSHTransportDiscoveryOverrideSkipsProbes` — override set → no probe invocations recorded.
- `TestSSHTransportDiscoveryCached` — two `Run`s → probes recorded exactly once (first contact only).
- `TestSSHTransportDiscoveryNotFound` — all probes fail → `errors.Is(err, lima.ErrRemoteLimactlNotFound)`, message contains target + "set `limactl_path`" guidance; second `Run` retries probes (not cached).
- `TestSSHTransportError255` — fake exits 255 with stderr `ssh: connect to host ... Connection refused` → `errors.Is(err, lima.ErrSSHTransport)`.
- `TestSSHTransportErrorPassthrough` — fake exits 3 with limactl-style stderr → NOT ErrSSHTransport; error message contains `ssh`, target, `exit status 3`.
- `TestSSHTransportErrorPattern` — fake exits 1 with stderr `Permission denied (publickey)` → ErrSSHTransport (pattern wins over code).
- `TestSSHTransportBinaryNotFound` — `SSHPath: "definitely-not-a-real-binary-xyz"` → "ssh binary not found in PATH".
- `TestSSHTransportWorldWritable` — world-writable fake ssh → `ErrWorldWritableBinary`.
- `TestControllerViaSSHVersionCheck` — full stack: `NewController(ControllerOptions{Transport: sshTransport, VersionParser..., MinVersion, MaxVersion})` with fake ssh answering `--version` → `Limactl version 2.2.1`: first `Run("list")` records version probe (remoteCmd containing `--version`) before the list command; too-old fake → `ErrUnsupportedLimactlVersion`.

2. **Run → FAIL.**

3. **Implement** in `ssh_transport.go`:

```go
// remoteLimactlProbes locate limactl on a remote host, in order: shell PATH,
// Homebrew, then the historical /usr/local location.
func remoteLimactlProbes() []string {
	return []string{
		"command -v limactl 2>/dev/null",
		"test -x /opt/homebrew/bin/limactl && echo /opt/homebrew/bin/limactl",
		"test -x /usr/local/bin/limactl && echo /usr/local/bin/limactl",
	}
}

// Run implements Transport: discovers the remote limactl on first contact,
// then executes it through ssh.
func (t *SSHTransport) Run(ctx context.Context, args []string, stdin io.Reader) (string, error) {
	if err := t.discoverLimactl(ctx); err != nil {
		return "", err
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

	for key, value := range t.environment {
		env[key] = value
	}

	parts := make([]string, 0, len(env)+len(args)+2)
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
// resolved with LookPath + verifyBinarySafeNamed like the local binary;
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

	resolvedPath, err := verifyBinarySafeNamed(path, "ssh")
	if err != nil {
		return "", err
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

	cmd := exec.CommandContext(ctx, resolvedPath)
	cmd.Args = append([]string{resolvedPath}, args...)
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
```

`classifySSHError` + `sshFailurePatterns()` exactly as in the design notes above (patterns via function, lowercase substring match against `cmdErr.Stderr`).

`errors.go` additions:

```go
// SSH transport errors.
var (
	// ErrSSHTransport marks transport-level failures: ssh itself failed
	// (exit 255 — connection, authentication, host-key problems — or a
	// known ssh-level stderr pattern) rather than the remote limactl.
	ErrSSHTransport = errors.New("ssh transport failure")
	// ErrRemoteLimactlNotFound is returned when limactl cannot be found on
	// a remote host through the probe chain.
	ErrRemoteLimactlNotFound = errors.New("limactl not found on remote host")
)
```

`helpers/test.go`: add `CreateFakeScriptCommand` as described.

4. **Run → PASS** (`make test_unit`). Commit: `feat(lima): SSHTransport exec, remote limactl discovery, and transport error classification`

---

### Task 5: Service wiring — `Transport` through `NewDefaultServiceOptions` + full-stack fake-ssh test

**Files:**
- Modify: `internal/lima/service.go`
- Test: `internal/lima/service_test.go` (append)

**Steps:**

1. **Write failing test** — `TestServiceViaSSHTransport`: build `NewSSHTransport` with a fake ssh that answers (branch on remoteCmd): `--version` → `Limactl version 2.2.1`; probes → discovered path; `list --json` → one instance JSON line (reuse the JSON shape from existing instance tests / `helpers` builders). Then:

```go
svc := lima.NewDefaultServiceWith(lima.NewDefaultServiceOptions{
	Transport:    sshTransport,
	Timeout:      5 * time.Second,
	StartTimeout: 5 * time.Second,
})

instances, err := svc.ListAllInstances(ctx)
// assert parsed instances; assert recorded ssh argv shows: version probe +
// discovery (if no override) + list — each exactly once (caching).
```

Also `TestServiceLocalDefaultUnchanged`: `NewDefaultServiceWith` without Transport still uses local exec (existing fake-limactl pattern) — guards the default path.

2. **Run → FAIL** (`Transport` field doesn't exist).

3. **Implement:**
- `NewDefaultServiceOptions` gains:

```go
	// Transport, when non-nil, executes limactl through it (e.g. an
	// SSHTransport for a remote host) instead of the default local exec.
	// Path/Home still configure the Controller; the transport owns exec.
	Transport Transport
```

- `newDefaultController`: add `Transport: opts.Transport` to the `ControllerOptions` literal.

4. **Run → PASS** (`make test_unit` full). Run `make lint`.
5. Commit: `feat(lima): wire Transport through service construction`

**Phase 1 gate:** `make test_unit && make lint` green; `internal/lima` coverage still ~100% (check `go tool cover -func=.coverage.out | tail -1`).

---

# Phase 2 — Provider configuration + registry

### Task 6: Provider schema — `ssh_path` + `hosts` + validation

**Files:**
- Modify: `internal/provider/{provider,constants,errors}.go`
- Test: `internal/provider/provider_configure_test.go`

**Constants to add** (`constants.go`; note `attrHosts = "hosts"`, `attrHost = "host"`, `attrUser = "user"`, `attrLimactlPath`, `attrLimaHome` already exist — reuse):

```go
	attrSSHPath      = "ssh_path"
	attrPort         = "port"
	attrIdentityFile = "identity_file"
	localHostName    = "local" // in the defaults block or near statusRunning
```

**Sentinels** (`provider/errors.go`, match existing style):

```go
var (
	ErrReservedHostName = errors.New("reserved host name")
	ErrInvalidHostName  = errors.New("invalid host configuration")
	ErrUnknownHost      = errors.New("unknown host")
)
```

**Schema** — add to `Provider.Schema` Attributes:

```go
			attrSSHPath: schema.StringAttribute{
				Optional:    true,
				Description: "Path to the ssh binary used for remote hosts. Defaults to `ssh`.",
			},
			attrHosts: schema.MapNestedAttribute{
				Optional:    true,
				Description: "Remote hosts managed over SSH, keyed by host name (referenced by resource `host` attributes). The implicit local host needs no entry. Each value: host (required), user, port, identity_file, limactl_path, lima_home.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						attrHost: schema.StringAttribute{
							Required:    true,
							Description: "Hostname or `user@host`.",
						},
						attrUser: schema.StringAttribute{
							Optional:    true,
							Description: "SSH user, overriding the ssh configuration.",
						},
						attrPort: schema.Int64Attribute{
							Optional:    true,
							Description: "SSH port. Defaults to 22.",
						},
						attrIdentityFile: schema.StringAttribute{
							Optional:    true,
							Description: "SSH identity file (`ssh -i`).",
						},
						attrLimactlPath: schema.StringAttribute{
							Optional:    true,
							Description: "Fixed remote limactl path; omit for auto-discovery.",
						},
						attrLimaHome: schema.StringAttribute{
							Optional:    true,
							Description: "Remote LIMA_HOME. Defaults to `~/.lima` on the remote.",
						},
					},
				},
			},
```

(Verified against terraform-plugin-framework v1.19.0: `provider/schema.MapNestedAttribute` exists with `NestedObject NestedAttributeObject`; map-of-object reflects into `map[string]struct`.)

**Model + validation:**

```go
// providerModel gains:
	SSHPath types.String               `tfsdk:"ssh_path"`
	Hosts   map[string]hostConfigModel `tfsdk:"hosts"`

// hostConfigModel mirrors one hosts map value.
type hostConfigModel struct {
	Host         types.String `tfsdk:"host"`
	User         types.String `tfsdk:"user"`
	Port         types.Int64  `tfsdk:"port"`
	IdentityFile types.String `tfsdk:"identity_file"`
	LimactlPath  types.String `tfsdk:"limactl_path"`
	LimaHome     types.String `tfsdk:"lima_home"`
}
```

`validateHosts` (new file `internal/provider/hosts.go` — keeps provider.go lean): returns `[]HostConfig` sorted by name (deterministic construction). Rules, in order, each a distinct error wrapping the sentinel:
1. `name == localHostName` → `ErrReservedHostName` ("... is reserved for the implicit local host").
2. `strings.Contains(name, "/")` → `ErrInvalidHostName` ("... must not contain '/' (IDs are <host>/<name>)").
3. `host` null/unknown/empty → `ErrInvalidHostName` ("hosts.<name>.host is required").
4. `user` set AND `host` contains `@` → `ErrInvalidHostName` (conflict, mention both values).
5. `port < 0` → `ErrInvalidHostName` ("port must be positive"). (0/unset → 0; SSHTransport defaults.)

**Configure:** after timeouts, `hosts, err := validateHosts(&model)` → on error `resp.Diagnostics.AddError("Invalid Lima Provider Configuration", err.Error())`. Replace the factory call with:

```go
	client, err := p.factory(FactoryInput{
		LimactlPath:  model.LimactlPath.ValueString(),
		LimaHome:     model.LimaHome.ValueString(),
		Timeout:      timeout,
		StartTimeout: startTimeout,
		SSHPath:      model.SSHPath.ValueString(),
		Hosts:        hosts,
	})
```

(`FactoryInput`/`HostConfig` types land in Task 7; for THIS task define them in client.go as part of the new `ServiceFactory` signature — the old `ServiceFactory func(limactlPath, limaHome string, timeout, startTimeout time.Duration)` is replaced. Update `provider_configure_test.go`'s existing factory stubs accordingly.)

**Tests** (`provider_configure_test.go`):
- `TestProviderConfigureHostsValidation` — table of invalid configs → expected sentinel + message fragment: `hosts.local` key; `hosts."a/b"`; missing `host`; `user` + `user@host`; negative port. Each asserted via `resp.Diagnostics` errors / factory-not-called.
- `TestProviderConfigureHostsParsed` — valid two-host map → factory receives sorted `[]HostConfig` with all fields mapped (assert via a recording factory stub).
- Existing configure tests updated for the new factory signature (defaults still work: no hosts → nil slice, `SSHPath` "" ).

**Run → FAIL → implement → PASS.** Commit: `feat(provider): hosts and ssh_path provider configuration with validation`

---

### Task 7: `Client` registry — `ForHost`, names, `HostServices`

**Files:**
- Modify: `internal/provider/client.go`
- Test: `internal/provider/client_test.go` (new; or append to provider_test.go — follow file layout)

**Implementation** (full replacement of client.go's `Client`/`ServiceFactory`):

```go
// HostServices aggregates the domain services for one host. The concrete
// lima.Service satisfies all five interfaces; one Service per host means
// per-host KeyedLocks by construction.
type HostServices struct {
	Host     domain.HostService
	Instance domain.InstanceService
	Disk     domain.DiskService
	Network  domain.NetworkService
	Snapshot domain.SnapshotService
}

// HostConfig is one validated remote host declaration from the provider
// configuration.
type HostConfig struct {
	Name         string
	Target       string
	User         string
	Port         int
	IdentityFile string
	LimactlPath  string
	LimaHome     string
}

// FactoryInput is the full provider configuration handed to a ServiceFactory.
type FactoryInput struct {
	LimactlPath  string
	LimaHome     string
	Timeout      time.Duration
	StartTimeout time.Duration
	SSHPath      string
	Hosts        []HostConfig
}

// ServiceFactory builds the per-host client registry from the provider
// configuration. Empty strings fall back to the concrete implementation's
// defaults (limactl binary lookup on PATH, ~/.lima).
type ServiceFactory func(FactoryInput) (*Client, error)

// Client resolves per-host domain services. The implicit local host is always
// available; remotes are the hosts declared in the provider configuration.
type Client struct {
	Local   HostServices
	Remotes map[string]HostServices
}

// ForHost returns the services for the named host. Empty names and "local"
// resolve to the local host; unknown names fail with ErrUnknownHost listing
// the configured names.
func (c *Client) ForHost(name string) (HostServices, error) { ...as specified... }

// AllNames returns every host name: "local" first, then remotes sorted.
func (c *Client) AllNames() []string { ... }

// RemoteNames returns the declared remote host names, sorted.
func (c *Client) RemoteNames() []string { ... }
```

**Tests:**
- `TestClientForHostLocal` — `""` and `"local"` → Local.
- `TestClientForHostRemote` — declared name → its services.
- `TestClientForHostUnknown` — `errors.Is(err, ErrUnknownHost)`, message contains unknown name + configured names.
- `TestClientNames` — AllNames: local first + sorted remotes; RemoteNames sorted; empty remotes → `["local"]` / `[]`.

Also update `fakes_test.go` + any test constructing `provider.Client{Host: ..., ...}` to the new shape (search `limaProvider.Client{` / `&Client{` in provider tests; the fakes keep satisfying the domain interfaces — only the Client literal changes: `Client{Local: HostServices{Host: ..., Instance: ...}, Remotes: map[string]HostServices{}}`).

**Run → FAIL → PASS** (`make test_unit`). Commit: `feat(provider): per-host client registry with ForHost resolution`

---

### Task 8: `main.go` — composition root builds one service per host

**Files:**
- Modify: `main.go`

**Implementation:**

```go
func limaFactory(input limaProvider.FactoryInput) (*limaProvider.Client, error) {
	if input.LimactlPath == "" {
		input.LimactlPath = defaultLimactlPath
	}

	if input.LimaHome == "" {
		home := os.Getenv("HOME")
		if home == "" {
			return nil, errMissingLimaHome
		}

		input.LimaHome = filepath.Join(home, defaultLimaHomeDir)
	}

	localOpts := lima.NewDefaultServiceOptions{
		Path:         input.LimactlPath,
		Home:         input.LimaHome,
		Timeout:      input.Timeout,
		StartTimeout: input.StartTimeout,
	}

	local := lima.NewDefaultServiceWith(localOpts)

	remotes := make(map[string]limaProvider.HostServices, len(input.Hosts))

	for _, host := range input.Hosts {
		transport, err := lima.NewSSHTransport(lima.SSHTransportOptions{
			SSHPath:      input.SSHPath,
			Target:       host.Target,
			User:         host.User,
			Port:         host.Port,
			IdentityFile: host.IdentityFile,
			LimactlPath:  host.LimactlPath,
			Home:         host.LimaHome,
		})
		if err != nil {
			return nil, fmt.Errorf("host %q: %w", host.Name, err)
		}

		svc := lima.NewDefaultServiceWith(lima.NewDefaultServiceOptions{
			Transport:    transport,
			Timeout:      input.Timeout,
			StartTimeout: input.StartTimeout,
		})

		remotes[host.Name] = limaProvider.HostServices{
			Host: svc, Instance: svc, Disk: svc, Network: svc, Snapshot: svc,
		}
	}

	return &limaProvider.Client{
		Local: limaProvider.HostServices{
			Host: local, Instance: local, Disk: local, Network: local, Snapshot: local,
		},
		Remotes: remotes,
	}, nil
}
```

Add `"fmt"` import. Note: remote `NewDefaultServiceOptions` leaves `Path`/`Home` empty — the transport owns remote exec; `normalizeDefaultServiceOptions` fills harmless defaults. `provider.New(limaFactory, version)` is unchanged (signature matches the new `ServiceFactory` type).

**Verify:** `make build` + `make test_unit` (provider tests exercise Configure with the new factory type; main itself has no unit tests — composition root).
**Commit:** `feat: wire per-host services and SSH transport in the composition root`

**Phase 2 gate:** `make test_unit && make lint && make build` green.

---

# Phase 3 — `host` attribute, host-qualified IDs, `lima_hosts`

### Task 9: ID helpers

**Files:**
- Create: `internal/provider/hostid.go`
- Test: `internal/provider/hostid_test.go`

**Implementation** (exact code in the spec discussion — see "Decision log"):

```go
func qualifyResourceID(host, name string) string          // host + "/" + name
func splitResourceID(id string) (host, name string, err error) // Cut at FIRST "/" (names never contain "/")
func splitSnapshotImportID(id string) (host, instance, tag string, err error) // strings.Split, exactly 3 non-empty parts
func hostFromModel(host types.String) string             // null/unknown → localHostName
```

Error messages: `"invalid resource ID %q: expected <host>/<name>"` and `"invalid snapshot import ID %q: expected <host>/<instance>/<tag>"`.

**Tests:** table-driven — round-trip qualify/split; `"local/playground"` → `("local", "playground")`; `"ci/ci-runner"`; split errors (`"nosep"`, `"/x"`, `"x/"`, `""`); snapshot split valid `"ci/runner/tag1"` and errors (`"a/b"` 2 parts, `"a/b/c/d"` 4 parts, empty parts); `hostFromModel` null/unknown/value cases.

**Commit:** `feat(provider): host-qualified ID helpers`

---

### Task 10: `lima_disk` + `lima_network` resources — host attribute + qualified IDs

**Files:**
- Modify: `internal/provider/resource_disk.go`, `internal/provider/resource_network.go`, `internal/provider/model.go` (DiskModel, NetworkModel gain `Host types.String \`tfsdk:"host"\``), their `*_test.go`, `fakes_test.go` if needed
- Pattern source: `resource_disk.go` (read first)

**Per resource:**
1. Schema: add

```go
			attrHost: schema.StringAttribute{
				Optional: true,
				PlanModifiers: []planmodifier.String{
					stringdefault.DefaultString(localHostName),
					stringplanmodifier.RequiresReplace(),
				},
				Description: "Host where the resource lives. Defaults to the implicit local host.",
			},
```

Import: `stringdefault "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"`.

2. Struct: replace the single service field with `client *Client` (e.g. `type diskResource struct { client *Client }`); `Configure` stores `client` (nil-check behavior unchanged).
3. `Create`: resolve `services, err := r.client.ForHost(hostFromModel(model.Host))` → diagnostic `"Invalid Host"` on error; call `services.Disk...` / `services.Network...`; set `model.ID = types.StringValue(qualifyResourceID(hostFromModel(model.Host), cfg.name))`.
4. `Read`/`Update`/`Delete`: resolve from the state/plan model's `Host` the same way (Read: host from state; Update: plan; Delete: state).
5. `ImportState`: parse with `splitResourceID(req.ID)` → error diagnostic `"Invalid Import ID"`; then set `attrHost`, keep `ImportStatePassthroughID` for `attrID`, set `attrName` from the parsed name (disk today also sets name — keep; network matches its current behavior + host).
6. Models: `ApplyDisk`/`ApplyNetwork` unchanged (ID qualification happens in the resource, not the model).

**Tests** (extend `resource_disk_test.go`, `resource_network_test.go`):
- host defaults to `local` when unset (plan via DefaultString — test through existing harness patterns; the file's fake-service tests assert `client.ForHost` receives `"local"`).
- explicit `host = "ci"` → services resolved for `ci` (fake remotes in the test client); operations hit the remote fake.
- unknown host → `"Invalid Host"` diagnostic, `ErrUnknownHost` in message.
- Create sets ID `ci/data` (host-qualified); Read of state ID works; `ImportState` with `"ci/data"` sets host+name+ID; invalid import (`"nosep"`) errors.
- Changing host in plan → framework RequiresReplace (assert via plan modifier presence test following existing patterns in the file).

**Run → FAIL → PASS.** Commit: `feat(provider): host attribute and host-qualified IDs for lima_disk and lima_network`

---

### Task 11: `lima_instance` resource — host attribute + qualified IDs

**Files:**
- Modify: `internal/provider/resource_instance.go`, `internal/provider/model.go` (InstanceModel gains `Host`), `resource_instance_test.go`

Same pattern as Task 10, with instance specifics:
- `Create`: after successful create + side effects, `model.ID = types.StringValue(qualifyResourceID(host, cfg.name))` (today it sets the bare name — locate the ID assignment in Create/refresh and qualify it; check `refreshInstance`/`ApplyInstance` usage in model.go:108+).
- `Read`: resolve host from state; `ErrInstanceNotFound` → remove (unchanged logic).
- `ImportState` (resource_instance.go:866, today passthrough + name): parse `<host>/<name>` → set host, ID (passthrough), name.
- All service calls (`r.service.*` today, incl. `ExecInInstance`, verify/resolve template) go through the resolved `HostServices` — instance uses Instance + (for clone/verify) the same service set.
- `ModifyPlan` socket-path validation etc.: unchanged (host-independent).

**Tests:** mirror Task 10's set (default local, explicit remote, unknown host, qualified ID, import parse + errors, RequiresReplace) + one regression: existing local-instance tests keep passing unchanged in behavior (they should need only client-shape updates).

**Commit:** `feat(provider): host attribute and host-qualified IDs for lima_instance`

---

### Task 12: `lima_snapshot` — three-part import + host-qualified snapshot IDs

**Files:**
- Modify: `internal/provider/resource_snapshot.go`, `internal/provider/model.go` (SnapshotModel gains `Host`), `resource_snapshot_test.go`

**Specifics (from the design, operator-approved):**
- Schema: `attrHost` as in Tasks 10–11; update the resource `MarkdownDescription` import sentence to `Import with an ID of \`<host>/<instance>/<tag>\`.`
- `Create`: `ForHost(hostFromModel(model.Host))` → `services.Snapshot.CreateSnapshot` → `FindSnapshotByTag` → `model.ApplySnapshot(snap)` → **then** `model.ID = types.StringValue(qualifyResourceID(host, snap.ID))` (state ID is `<host>/<lima-snapshot-id>`; ApplySnapshot sets the bare Lima ID — overwrite after).
- `Read`: resolve host from state; bare snapshot ID = `splitResourceID(model.ID.ValueString())` name part (state ID is host-qualified; `findSnapshotIndex` compares against `snap.ID` — the bare part); instance-gone logic unchanged.
- `ImportState`: `splitSnapshotImportID(req.ID)` → exactly-3 error diagnostic; `ForHost(host)`; `FindSnapshotByTag`; `ApplySnapshot`; set Host/Instance/Tag + qualified ID.
- `ModifyPlan` + `refreshSnapshot`: resolve services via the model's host (best-effort silent-skip behavior unchanged).
- `Delete`: resolve host from state; unchanged error handling (`ErrSnapshotNotFound`, instance-gone).

**Tests:** import `"ci/runner/tag1"` works (remote fake); import `"runner/tag1"` (2 parts) and `"a/b/c/d"` (4 parts) → `"Invalid Import ID"`; Create state ID == `"ci/<snapID>"`; Read matches bare ID; host change → replace; unknown host diagnostic. Update existing snapshot tests for the new ID shape (state IDs now `local/<snapID>`).

**Commit:** `feat(provider): multi-host snapshots with three-part import and host-qualified IDs`

---

### Task 13: Data sources — `host` attribute + new `lima_hosts`

**Files:**
- Modify: `internal/provider/data_source_{host,instances,disks,networks}.go`, `internal/provider/provider.go` (register), `internal/provider/constants.go`, `internal/provider/model.go` (data-source models), `internal/provider/data_sources_test.go`
- Create: `internal/provider/data_source_hosts.go`

**Existing data sources** (lima_host, lima_instances, lima_disks, lima_networks):
- Schema: add `attrHost` as `schema.StringAttribute{Optional: true, Description: "Host to query. Defaults to the implicit local host."}` — **no plan modifiers** (data source schemas don't support them).
- Models: add the host field — match each file's existing model style (`hostModel` uses plain `string` fields; instances/disks/networks models use `types.String` — follow the file).
- Struct: store `client *Client` instead of the single service; `Configure` unchanged in shape.
- `Read`: `host := localHostName; if !model.Host.IsNull() && !model.Host.IsUnknown() { host = model.Host.ValueString() }` → `ForHost` → `"Invalid Host"` diagnostic on error → existing service calls via `services.Host` / `services.Instance` / `services.Disk` / `services.Network`.

**New `lima_hosts` data source** (pure config — no SSH, no service calls):

```go
// hostsModel holds the Terraform-visible state of the lima_hosts data source.
type hostsModel struct {
	Names       types.List `tfsdk:"names"`
	RemoteNames types.List `tfsdk:"remote_names"`
}

// hostsDataSource implements the lima_hosts data source: the hosts declared
// in the provider configuration, for driving for_each without hardcoded names.
type hostsDataSource struct {
	client *Client
}
```

- Metadata: `req.ProviderTypeName + "_hosts"`.
- Schema: `attrNames` (`names`) + `attrRemoteNames` (`remote_names`), both `schema.ListAttribute{Computed: true, ElementType: types.StringType}` with descriptions ("All host names, including the implicit local host." / "Declared remote host names only."). Constants `attrNames = "names"`, `attrRemoteNames = "remote_names"`.
- `Configure`: store client (nil-check like the others).
- `Read`: nil client → "Provider Not Configured"; else `Names = client.AllNames()`, `RemoteNames = client.RemoteNames()` via `types.ListValueFrom(ctx, types.StringType, ...)`.
- Register in `provider.DataSources`: `func() datasource.DataSource { return &hostsDataSource{client: nil} }`.

**Tests:** each existing data source gains host cases (default local, explicit remote via fake remotes, unknown host diagnostic); `lima_hosts`: names include local first + sorted remotes; remote_names excludes local; empty remotes → `["local"]` / `[]`.

**Commit:** `feat(provider): host attribute on data sources and lima_hosts data source`

**Phase 3 gate:** `make test_unit && make lint` green.

---

# Phase 4 — Docs, examples, verification, ROADMAP

### Task 14: Provider description, docs, examples, README

**Files:**
- Modify: `internal/provider/provider.go` (MarkdownDescription), `templates/index.md.tmpl` (review for "local host"-only wording), `README.md`, `docs/` (generated)
- Create: `examples/multi-host/main.tf` (+ README.md in the example dir if `examples/basic` has one — check first)

**Steps:**
1. Provider `MarkdownDescription`: `"Manages Lima VMs, disks, and networks on the local host."` → `"Manages Lima VMs, disks, and networks on one or more hosts — the local machine plus any number of remote hosts reached over SSH."`
2. `templates/index.md.tmpl`: scan for local-only claims; adjust minimally (multi-host sentence + link to the example).
3. `examples/multi-host/main.tf` — model on `examples/basic` (same `required_providers`/validation setup; check how existing examples are validated with `tofu validate` against the locally built provider and mirror it exactly). Content:

```hcl
provider "lima" {
  # The implicit local host needs no entry.
  hosts = {
    ci = {
      host = "ci.example.com"
      user = "deploy"
    }
  }
}

data "lima_hosts" "all" {}

# One instance per remote host — no hardcoded names.
resource "lima_instance" "ci_runner" {
  for_each = toset(data.lima_hosts.all.remote_names)

  host     = each.key
  name     = "ci-runner"
  template = "default" # mirror examples/basic's working template usage
}

# The local host works exactly as before.
resource "lima_instance" "playground" {
  name     = "playground"
  template = "default"
}
```

(Adjust template/images to whatever `examples/basic` uses so `tofu validate` passes.)

4. `README.md`: short "Remote hosts" section: `hosts` provider config snippet, `host` attribute, `lima_hosts` + `for_each` fleet example, security note (delegates to your SSH config; `BatchMode=yes`), pointer to the example dir.
5. `make docs && make docs-check` — generated `docs/` must include `data-sources/hosts.md` and the updated resource pages (host attribute).
6. Validate the example with the same mechanism existing examples use.
7. Commit: `docs: multi-host documentation, example, and regenerated registry docs`

---

### Task 15: Full verification + coverage closure

**Steps:**
1. `make lint` — fix any findings (no nolint; adjust code/comments).
2. `make test_unit` — then `go tool cover -func=.coverage.out | tail -1` → target **100%** combined. Add tests for any uncovered branch in new code (transport edge cases, validation rules, ForHost, data sources). Do not delete coverage-requiring code to hit the number.
3. `make build`.
4. `make test_acc` — regression gate on macOS with real `limactl`: the LocalTransport refactor + version check must not change local acceptance behavior. (Version check now runs on first contact for acc Services too — real limactl answers `--version`, so this passes; if any acc fake-based helper breaks, add `--version` to the fake's command map.)
5. `make docs-check`.
6. Commit any fixes: `test: close coverage gaps for multi-host support` (or per-area commits).

---

### Task 16: ROADMAP → Done

**Files:**
- Modify: `ROADMAP.md`

Move "Remote Lima hosts over SSH (multi-host)" from Current priorities to the top of **Done** (newest first), summarizing: per-resource `host` attribute + `hosts` provider config; SSH transport beneath the Controller (`LocalTransport`/`SSHTransport`, BatchMode, discovery probe chain); lazy per-host limactl resolution + version check for local and remote; `lima_hosts` data source; host-qualified IDs (`<host>/<name>`, snapshot `<host>/<instance>/<tag>` import); `ErrSSHTransport` error class. Remove the now-empty "Current priorities" section (or leave a placeholder only if another priority exists). Cross-check `AGENTS.md` layout section still accurate (no structural change expected).

Commit: `docs: mark multi-host SSH support done in ROADMAP`

---

## Optional Task 17: Docker sshd transport-integration test

> **Execution note (2026-12-07):** Skipped — Docker is not installed on the
> host (`docker`, `colima`, `podman` all absent). The task is defense-in-depth
> only; the unit fake-ssh suite is the approved workhorse and covers
> quoting/exit-code/PATH behavior. Revisit if a Docker-capable environment
> becomes available.

Design-approved as **optional**; a VM cannot run nested Lima, so this validates quoting/exit-code/PATH behavior against a REAL shell. Skip cleanly (never fail CI) unless Docker is available.

**Files:**
- Create: `internal/lima/ssh_transport_docker_test.go`

**Approach:**
- Guard: `exec.LookPath("docker")` + `docker info` ping; `t.Skip` otherwise. Mark `helpers.SkipTestUnit(t)` first, `t.Parallel()` per file convention.
- Build/run a minimal container: alpine + `openssh`, ephemeral ed25519 keypair generated in the test (write to tmpDir), `authorized_keys` mounted, sshd on `127.0.0.1:<random free port>`, stub `/usr/local/bin/limactl` shell script (answers `--version` with `Limactl version 2.2.1`, `list --json` with canned JSON).
- `SSHTransportOptions{SSHPath: "ssh" (real), Target: "127.0.0.1", Port: <port>, User: "root", IdentityFile: <key>, ...}` — wait: host-key verification. Use `-o StrictHostKeyChecking=accept-new`? The provider adds only `BatchMode=yes`; for the test, pre-populate a custom `known_hosts`... the provider doesn't expose UserKnownHostsFile. Simplest: in the test, set `HOME` env for the test process to a tmpDir with `known_hosts` populated by `ssh-keyscan` of the container port. (Document this in the test.)
- Assertions: `Run(ctx, []string{"list", "--json"})` returns the stub JSON; an arg with a space + single quote round-trips (quoting against a real shell); stub exit code 3 → `CommandError` passthrough (not `ErrSSHTransport`); wrong port → `ErrSSHTransport` (connection refused).
- Teardown: remove container in `t.Cleanup`.
- If infrastructure friction exceeds ~1 hour of build time, STOP and leave a note in the plan file — the unit fake-ssh suite is the approved workhorse; this test is defense-in-depth only.

Commit (if landed): `test(lima): optional Docker sshd integration test for SSHTransport`

---

## Final checklist (before declaring done)

- [x] `make lint` green, no nolint introduced
- [x] `make test_unit` green — coverage 99.8% provider / 99.7% lima, not the
      100% combined target: the remaining lines are pre-existing documented-
      unreachable branches (defensive nil guards in `refreshDisk`/
      `refreshInstance`/`refreshNetwork`; `filepath.Abs`/symlink-perm/TOCTOU
      guards with `// coverage:` comments in `internal/lima`). All code added
      by this plan is 100% covered (ledger Task 15 ruling; operator approved).
- [x] `make test_acc` green (real limactl 2.3.0: 77 PASS / 0 FAIL / 1 skip —
      `TestAccSnapshotLifecycle`, pre-existing `qemu-img` absence)
- [x] `make build` + `make docs-check` green
- [x] `examples/multi-host` validates (all 8 examples pass `tofu validate`)
- [x] ROADMAP updated; every task committed with a conventional commit
- [x] Design doc decisions all honored (see Decision log) — deviations documented here