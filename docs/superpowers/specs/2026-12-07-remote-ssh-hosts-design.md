# Design: Multi-host Lima over SSH (remote hosts)

**Date:** 2026-12-07
**Status:** Final draft — builder-check complete, all open questions resolved; pending operator approval

## Intent and why

The provider manages Lima on **one** host: the machine running Terraform. Lima
has no server/remote mode (`limactl` operates the local `LIMA_HOME` directly —
verified against `external/lima-source`), so the only way to manage Lima on a
**remote** macOS host is to run each `limactl` invocation through a remote shell
(SSH).

This feature lets a single provider configuration manage **N hosts** (the local
machine plus any number of remotes) and replicate the same resource configuration
across them — a "fleet" — without repeating resource blocks or hardcoding host
names. It is ROADMAP "Next 1: Remote Lima hosts over SSH".

## Goals

- Manage Lima on N hosts from one provider config: the implicit `local` host plus
  declared remotes.
- Replicate one resource configuration across hosts via `for_each`, driven by a
  `lima_hosts` data source (no hardcoded host names in resources).
- Keep local first-class and SSH-free: `host` defaults to `"local"`, no SSH
  required, same schema semantics. Local resources also get a fail-fast limactl
  **version check** on first contact — the version check becomes a live check for
  every host, local and remote (operator decision).
- Fail fast with actionable errors when a remote is unreachable, `limactl` is
  missing, or the remote version is out of range.

## Non-goals

- **No provider-managed SSH identity or host keys.** Authentication and host-key
  verification are delegated to the user's `~/.ssh/config`, `known_hosts`, and
  ssh-agent (see Security).
- **No real remote-Lima end-to-end test in CI.** A VM cannot run nested Lima
  (Virtualization.framework lacks practical nested virtualization), so CI can only
  exercise the SSH *transport* with a stubbed `limactl`. Real remote-Lima E2E
  requires a real second host and stays out of scope until one exists.
- **No moving resources between hosts.** Changing a resource's `host` is a
  destroy+create (Replace); a VM is not migrated.
- **No change to the `domain` service interfaces.** The SSH transport lives *below*
  the Controller; resources still depend only on `domain` interfaces.

## Constraints

- All Lima CLI interaction flows through Controller → Service. The transport is a
  layer beneath the Controller; nothing else calls `ssh` or `limactl`.
- The provider layer depends only on `domain` interfaces; concrete transports are
  constructed in `main.go` (composition root).
- `//nolint:` prohibited; `make lint` (golangci-lint v2) must pass; `.golangci.yaml`
  not edited.
- Test conventions: `helpers.SkipTestUnit(t)`/`SkipTestAcc(t)` first, `t.Parallel()`,
  helpers call `t.Helper()`.
- terraform-plugin-framework capabilities constrain the config schema (see the
  host-declaration syntax note under Provider configuration).

## Approaches considered

1. **Multi-host via aliased providers (one `provider` block per host).** Rejected
   as the primary model: `provider = lima.<alias>` must be a static reference, so
   `for_each` cannot span hosts — the same fleet config must be repeated per host,
   and there is no single place that knows all hosts. Kept only as the degenerate
   "local default" case (a provider block with no `ssh`/hosts).
2. **Single provider, hosts declared once, per-resource `host` attribute.**
   **Chosen.** `host` is plain data, so `for_each` works; a `lima_hosts` data source
   exposes the configured names so resources never hardcode them. Cost: every
   resource/data source gains a `host` attribute and the state ID becomes
   host-qualified. The provider is unpublished (0.x), so this breaking change is
   cheap now.
3. **Transport design: an abstraction beneath the Controller** vs. "Controller
   prepends `ssh` to argv". **Chosen: the abstraction.** It keeps local and remote
   execution symmetric, matches the ROADMAP's "transport abstraction beneath it",
   and isolates SSH concerns (quoting, BatchMode, remote resolution) from the
   Controller's argv/error logic.

## Design

### Provider configuration

New provider attributes:

- `ssh_path` (optional string, default `"ssh"`): the ssh binary the provider
  execs. Mirrors `limactl_path`; doubles as the test seam for the fake-ssh unit
  tests.
- `hosts` (optional map of host configs): declares the remote hosts. Each value:
  - `host` (required) — hostname or `user@host`.
  - `user` (optional) — overrides the ssh-config user.
  - `port` (optional int, default 22).
  - `identity_file` (optional) — maps to `ssh -i`.
  - `limactl_path` (optional) — fixed remote binary; omit for auto-discovery.
  - `lima_home` (optional) — remote `LIMA_HOME`; default `~/.lima` on the remote.

Existing attributes keep their meaning for the **implicit `local` host**:
`limactl_path`/`lima_home` configure local; `timeout_seconds`/`start_timeout_seconds`
apply to every host.

`local` is **implicit and reserved**: it is always available, is the default for
the `host` attribute, and declaring `hosts.local` (or any attempt to name a remote
`local`) is a validation error.

> **Syntax note:** the discussion used `host "ci" { ... }` blocks.
> terraform-plugin-framework has no named blocks for provider config, so the
> concrete representation is the `hosts` **map attribute** above — same concept
> (declare once, reference by name), supported syntax.

### Transport abstraction (internal/lima)

A `Transport` interface beneath the Controller executes a logical `limactl` command:

```go
type Transport interface {
    // Run executes limactl with args (and optional stdin) and returns stdout.
    Run(ctx context.Context, args []string, stdin io.Reader) (string, error)
}
```

- **`LocalTransport`** — today's behavior: `LookPath`, `verifyBinarySafe`, env
  (`LIMA_HOME`, extras), `Setsid`, `WaitDelay`, direct exec of `limactl`.
- **`SSHTransport`** — execs `ssh` with a remote `limactl` command:
  `ssh [-o BatchMode=yes] [-p PORT] [-i IDENTITY] [user@]host -- <remote cmd>`,
  where `<remote cmd>` inlines env (`env K=V … <limactl> <args>`) and **shell-quotes
  every argument** so spaces/special chars survive the remote shell. The resolved
  remote `limactl` path and its discovery are cached per host.

The Controller keeps building the logical argv, parsing versions, and mapping
errors; **process execution moves to the Transport**. `CommandError` construction
and stderr sanitization (logrus parsing, progress filtering) are shared by both
transports — the remote `limactl` stderr has the same format.

Exact interface split, the quoting mechanism (library vs. careful manual quoting —
must be unit-tested), and where discovery/version-check live are **left to the
builder**, constrained by: resources never build command lines, and `ssh`/`limactl`
are called only here.

### Multi-host client registry (internal/provider)

Today `provider.Client` aggregates one set of services and `ServiceFactory` builds
one client per Configure. Multi-host changes this to a **registry**:

- `Client` resolves a per-host service set: `ForHost(name) (hostServices, error)`.
  Unknown host → a clear diagnostic.
- `ServiceFactory` takes the full provider config (hosts map, `ssh_path`, timeouts)
  and builds one `lima.Service` (with the right transport) **per host**, plus the
  implicit `local`.
- Each resource/data source reads its `host` attribute (default `"local"`) and
  resolves the matching services.

Because each host gets its **own** `lima.Service`, it gets its **own** KeyedLock —
locks are per-host by construction, with no cross-host collision. No locking change
is required beyond constructing one Service per host.

### Resource `host` attribute, ID, and import

- Every resource and data source gains `host` (optional string, default `"local"`,
  `RequiresReplace`).
- The state ID is **host-qualified for all hosts** `<host>/<name>` — including
  `local` (`local/playground`, `ci/ci-runner`) — so IDs are unambiguous across
  hosts and there is a **single parse rule** (no bare-local special case). Import
  is explicit: `terraform import 'lima_instance.web["ci"]' ci/ci-runner`.
- Changing `host` forces replacement (no VM migration).
- Host names must not contain `/` (validated), since IDs use `<host>/<name>`.

**`lima_snapshot` exception.** Its state ID is the Lima-assigned snapshot ID (not a
name) and today its import is two-part `<instance>/<tag>`. Under multi-host:

- Import ID: `<host>/<instance>/<tag>` — split into **exactly three** `/`-separated
  parts (anything else is a clear error).
- State ID: `<host>/<lima-snapshot-id>` (host-qualified for consistency).

### `lima_hosts` data source

New data source reflecting the provider's configured hosts (no SSH — pure config):

- `names` — all host names, including `local`.
- `remote_names` — only the declared remotes.
- (optional) `hosts` — a list of host detail objects.

This is what drives `for_each` without hardcoding names:

```hcl
data "lima_hosts" "all" {}

resource "lima_instance" "ci_runner" {
  for_each = toset(data.lima_hosts.all.remote_names)
  host     = each.key
  name     = "ci-runner"
  # ... shared config ...
}
```

### Existing data sources gain `host`

`lima_host`, `lima_instances`, `lima_disks`, `lima_networks` each take a `host`
attribute (default `"local"`) selecting which host to query.

### Error handling

- A new sentinel (e.g. `ErrSSHTransport`) marks **transport-level** failures:
  ssh exit 255, connection refused/timeout, `Permission denied (publickey)`, host
  key verification failure. Detection: ssh exit 255 plus known stderr patterns.
- `limactl` remote exit codes (1–254) pass through unchanged as `CommandError`.
- `CommandError` reports the wrapped command `ssh <target> limactl …`; args
  redaction and stderr sanitization are unchanged.

### `limactl` resolution and version check (all hosts)

- **Lazy, per host, on first contact** (chosen over eager): a host's `limactl` is
  resolved and version-checked the first time a resource/data source touches it —
  not at `Configure`. A down remote only fails the operation that uses it;
  `terraform plan` is **not** blocked by untouched or temporarily-down hosts.
- **Resolution:**
  - *Local:* `LookPath` + `verifyBinarySafe` (today's behavior).
  - *Remote:* probe chain `command -v limactl` → `/opt/homebrew/bin/limactl` →
    `/usr/local/bin/limactl`, or the `limactl_path` override.
  The resolved path is cached per host.
- **Version check runs for every host — local and remote — once per host on first
  contact, result cached.** `CheckVersion` (min 2.2.1, max-tested 2.3.0) runs
  against the resolved path and fails with an actionable error (remote missing →
  "set `limactl_path`"; too old → version message). This gives `CheckVersion` its
  **first production caller** — it is dead code today — per the operator's decision
  that local resources are version-checked too.
- `verifyBinarySafe` guards the **local** binary the provider execs: `limactl` for
  the local transport, `ssh` for remote transports. The remote `limactl`'s safety
  is the host owner's responsibility (we cannot inspect a remote filesystem) —
  documented.

## Security

Delegate to the user's SSH setup (chosen over provider-managed identity):

- The provider relies on `~/.ssh/config`, `known_hosts`, ssh-agent, and key files.
- It adds `-o BatchMode=yes` so it **never prompts**; an unknown host key or auth
  failure fails loudly with an actionable message instead of hanging.
- Explicit fields are minimal (`host`, `user`, `port`, `identity_file`); everything
  else (ProxyJump, certificates, options) stays in the user's ssh config.
- No SSH secrets or key material ever enters state or config.

## Decisions (made in conversation)

- **Path B** (single provider, hosts map, per-resource `host`) over aliased
  providers. Operator approved.
- **`local` implicit + reserved**, default for `host`. Operator approved.
- **`lima_hosts` data source** with `.names`/`.remote_names` to avoid hardcoded
  names. Operator approved.
- **Security: delegate to user SSH config** + `BatchMode=yes` + minimal fields.
  Operator approved.
- **Binary resolution: probe chain with `limactl_path` override**, cached, remote
  version check. Operator approved.
- **Errors: transport sentinel vs. limactl exit codes.** Operator approved.
- **Testing: fake-ssh unit tests as the workhorse** + optional Docker transport
  integration + `ssh_path` seam. Operator approved.

## Resolved during builder-check

- **Host-declaration syntax:** `hosts` map attribute (terraform-plugin-framework has
  no named blocks for provider config).
- **Connectivity/version checks:** **lazy per host** (first contact). Untouched or
  down hosts do not block `terraform plan`.
- **ID format:** `<host>/<name>` for **all** hosts including `local` — single parse
  rule, no bare-local case.
- **`lima_snapshot` IDs:** import `<host>/<instance>/<tag>` (exactly three parts);
  state ID `<host>/<lima-snapshot-id>`.
- **Version-check scope:** **all hosts (local + remote)**, once per host on first
  contact, result cached. Operator override of the builder-check's remote-only
  suggestion: local resources are version-checked too, giving `CheckVersion` its
  first production caller (it is dead code today).
- **Publication:** deferred by the operator ("later") → the provider is unpublished
  → the host-qualified ID change is a **free break, no state migration**. (Follow-up:
  ROADMAP.md still lists publication as priority #1; move it to "Later".)

## Left to the builder

- Exact `Transport` interface split and where discovery/version-check sit; the
  argument-quoting mechanism (must be unit-tested against spaces/special chars).
- `Client` registry shape and the resource/data-source plumbing to resolve a client
  by `host`; the new `ServiceFactory` signature.
- Host-map schema details and the `local`-reserved validation (also forbid `/` in
  host names, since IDs are `<host>/<name>`).
- Snapshot import three-part parse (`<host>/<instance>/<tag>`) and the
  host-qualified snapshot state ID.
- Per-host version-check trigger + caching (run `CheckVersion` once per host on
  first contact, for both local and remote), with unit coverage.
- Transport-vs-limactl error detection thresholds and message strings.
- Unit tests (fake ssh: command construction, quoting, env inlining, discovery
  chain, error mapping, `host` resolution, `lima_hosts` data source) and the
  optional Docker transport-integration test (skipped unless available).

## Testing strategy

- **Unit (workhorse):** a fake `ssh` binary via `helpers.CreateFakeCommand`, injected
  through `ssh_path`. Simulates the remote host (JSONL for `list --json`, exit codes,
  stderr). Covers transport logic, quoting, env inlining, discovery, error mapping —
  runs in the existing CI with no host.
- **Optional integration:** a Docker container running sshd + a stub `limactl`,
  exercised over real SSH to validate quoting/exit-code/PATH behavior against a real
  shell. Skipped unless Docker is available; needs no Lima (limactl is stubbed), so
  it can run on the ubuntu runner.
- **Real remote E2E:** deferred until a real second host exists (out of scope here).