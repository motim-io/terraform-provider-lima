# Roadmap

Prioritized by value vs. effort: **Now** = high/medium value with low effort;
**Next** = medium value with medium effort; **Later** = medium/low value with
medium/high effort, or deferred by decision. **Blocked** = cannot proceed
until an external condition is met. **Out of scope** = not part of the
provider's scope at the moment. Every entry states why it sits where it
does, so the boundary is a decision rather than an omission.

## Blocked

Cannot proceed until an external condition is met; each entry states why.
Unblocking paths are deliberately not proposed.

- **Terraform Registry publication** — deferred by operator. All automation
  is in place (`terraform-plugin-docs`, `make docs`/`docs-check`,
  `terraform-registry-manifest.json`, generated `docs/`, examples); only the
  human steps remain — create the `motim/lima` provider on a registry
  (registry.opentofu.org and registry.terraform.io both return 404) and push
  a release tag. The repository is live at
  `github.com/motim-io/opentofu-provider-lima` (the actual git remote),
  but `github.com/motim/terraform-provider-lima` — the intended future
  canonical URL for registry publication — is not yet created; links to it
  in docs were replaced with maintainer-contact fallbacks and are pending
  publication. Blocked: the remaining steps are human actions —
  the canonical repository URL is not yet created, the registry entry
  does not exist, and no release tag has been pushed.
- **Linux host support** — the current target is macOS, but Lima runs on
  Linux with qemu (the reference runs acceptance tests on ubuntu). Evaluate
  Linux acceptance paths, binary-safety checks, and docs before claiming
  support. (Supersedes the former README claim that "Lima itself only runs on
  macOS".) Strategic, high effort. Blocked: real Linux acceptance requires a
  Linux host with KVM — unavailable on the Apple Silicon development host,
  with no CI runners or remote Linux hosts.
- **Real remote E2E** — deferred until a real second host exists; today
  coverage is fake-ssh unit tests + local acceptance. High effort (needs
  infrastructure). Blocked: a real second host does not exist.

## Now

High/medium value, low effort — quick wins.

- **Audit 2026-12-19 remediation** — 29 validated findings (1 CRITICAL, 15 MEDIUM,
  13 LOW); see `docs/superpowers/specs/2026-12-19-audit-design.md` and
  `docs/superpowers/plans/2026-12-19-audit.md`. Top low-effort quick wins: fix the
  CRITICAL Windows binary-safety rejection (A4-C1 — advertised Windows support is
  non-functional); align the registry identity to `motim-io` (A6-M1 — every example
  fails `tofu init` post-publication); wire the clone path's side effects + `--set`
  (A4-M1/M2); fix the size-handling decimal/binary split (A5-M1 — silent ~7% memory
  shrink on edit). Full task breakdown in the plan.

_The first **Next** item — in-place edits for `mounts`, `port_forwards`,
`additional_disks` with drift reconciliation — shipped 2026-12-08 (see Done)._

## Next

Medium value, medium effort — substantive work.

_Three Next items shipped 2026-12-10 — instance rename, richer import, and
singular `lima_instance`/`lima_disk` data sources (see the 2026-12-10 audit
remediation entry in Done)._

_The last two Next items — the plan-time name shape validator and the
cross-attribute validation suite — shipped 2026-12-10 (see the 2026-12-10
plan-time validators entry in Done)._

_Both remaining Next items — examples language compliance and gateway-less
network acceptance coverage — shipped 2026-12-11 (see Done)._

## Later

Medium/low value with medium/high effort, or deferred by decision.

_All Later items shipped 2026-12-10/11 — dedicated error hints,
compatibility matrix, security workflow, docs-accuracy tests, and the
Docker sshd transport-integration test (see Done)._

## Done

Newest first.

- **Gateway-less network acceptance coverage 2026-12-11** —
  `TestAccNetworkBridgedWithoutGateway` in `internal/lima`: proves the only
  gateway-less mode works end-to-end — creates a bridged network with empty
  gateway + interface `en0` through the service layer (hermetic `LIMA_HOME`,
  cleanup registered before assertions, bounded host commands) and verifies
  the live list shows mode `bridged`, empty gateway, interface `en0`. Skips
  cleanly under `TF_TEST_TARGET=unit`; the real acceptance run passed on the
  dev host (limactl 2.3.1). The mode×gateway matrix is now documented in the
  `mode`/`gateway`/`interface` schema descriptions — matching
  `validateNetworkModeCombination` rule-for-rule — and flows into the
  generated docs (plan:
  `docs/superpowers/plans/2026-12-11-gateway-less-network.md`).
- **Examples language compliance 2026-12-11** — all 8 `examples/*/main.tf`
  translated from Portuguese to English (header/inline comments, output
  descriptions, `message`/`hint` attributes; text-only, zero semantic
  change), and a CI language guard added to the `examples` job: fails on any
  non-ASCII character in `examples/**/*.tf`, hardened to also fail on grep
  errors (exit ≥2) via an explicit exit-code capture under
  `bash -e -o pipefail` (plan:
  `docs/superpowers/plans/2026-12-11-examples-language.md`).
- **ROADMAP repository URL correction 2026-12-11** — the Blocked section's
  "Terraform Registry publication" entry no longer calls the GitHub
  repository URL "not yet live": it references the live repository at
  `github.com/motim-io/opentofu-provider-lima` (the actual git remote) and
  clarifies that `github.com/motim/terraform-provider-lima` is the intended
  future canonical URL for registry publication (not yet created); the
  Blocked summary was aligned to match, so the entry is internally
  consistent (finding F01; spec:
  `docs/superpowers/specs/2026-12-11-audit-design.md`; plan:
  `docs/superpowers/plans/2026-12-11-audit.md`).
- **Docker sshd transport-integration test 2026-12-11** — optional
  `TestSSHTransportDocker` in `internal/lima`: exercises the real
  `SSHTransport` against a live openssh container on the
  lima+containerd+nerdctl stack (stub `limactl`, canned-JSON round-trip,
  space+single-quote argument quoting, exit-3 passthrough as
  `*lima.CommandError`, closed-port failure as `domain.ErrSSHTransport`).
  Skips cleanly unless the Lima `default` instance is Running — never
  boots the VM in the unit suite; every host command runs under a
  bounded timeout (liveness guard, operator-endorsed); cleanup is
  registered before any resource-creating step so no failure path leaks
  the image, container, or guest dir. Runtime deviation from the spec
  (Colima+docker → lima+containerd+nerdctl) is an operator decision
  recorded in the plan (plan:
  `docs/superpowers/plans/2026-12-10-docker-sshd-transport-test.md`).
- **Docs-accuracy tests 2026-12-10** — mutability classifier
  (`ClassifyResourceAttribute`/`ClassifyDataSourceAttribute` driven by
  schema plan modifiers) plus the `internal/docgen` generator injecting a
  generated `## Mutability table` into all 12 docs pages; `make docs`
  runs tfplugindocs then the generator, and `docs-check` gates the full
  chain including injection idempotence. Accuracy tests verify the
  tables against schema plan modifiers, attribute coverage, and
  documented defaults against constants — stale or hand-edited docs fail
  the gate (plan:
  `docs/superpowers/plans/2026-12-10-docs-accuracy-tests.md`).
- **Error hints 2026-12-10** — `ErrDiskInUse`, `ErrInstanceExists`, and
  `ErrNetworkExists` sentinels with lima-layer classification and
  dual-`%w` wraps; dedicated `serviceError` diagnostics for six sentinel
  families (disk in use; disk/instance/network already exists; disk
  shrink refused; instance protected), each keeping the original error
  text and appending an actionable remedy — import hints use the
  `<host>/<name>` ID shape. Hints are additive text only; apply still
  fails on every hinted error (plan:
  `docs/superpowers/plans/2026-12-10-error-hints.md`).
- **Compatibility matrix 2026-12-10** — `scripts/compat.sh` + pinned
  version matrix running `fmt -check` + `validate` over every
  `examples/` dir against four CLI versions (OpenTofu 1.13.11/1.12.13,
  Terraform 1.17.3/1.16.7) via dev_overrides; `make compat` /
  `make compat-update`; dormant `.github/workflows/compat.yaml`
  activating once the repo is live on GitHub. The matrix caught a real
  bug: `examples/k8s` was missing the gateway attribute the provider's
  plan-time validation requires (plan:
  `docs/superpowers/plans/2026-12-10-compatibility-matrix.md`).
- **Security workflow 2026-12-10** — govulncheck pinned via mise +
  `make vulncheck`; dormant `.github/workflows/security.yaml`
  (govulncheck, CodeQL security-extended, dependency-review; SHA-pinned
  actions, least-privilege permissions, cron Mondays) activating with
  publication (plan:
  `docs/superpowers/plans/2026-12-10-security-workflow.md`).
- **Plan-time validators 2026-12-10** — the last two ROADMAP Next
  validations shipped: a name-shape validator enforcing Lima's instance-name
  rules at plan time — alphanumeric segments joined by single `.`, `_` or `-`
  separators, no `.yml`/`.yaml` suffix, and the approved 76-char limit,
  correcting the earlier 63-char figure to mirror Lima's
  `identifiers.Validate` `maxLength = 76` — and a cross-attribute validation
  suite: duplicate mount locations, duplicate port forwards, plain-mode
  warnings, and the socket-path budget against `LIMA_HOME`, shared with the
  apply-time guard via `helpers.SocketPathExcess` (plan:
  `docs/superpowers/plans/2026-12-10-next-validators.md`).
- **Provider-level `name_prefix`** — a validated `name_prefix` provider
  attribute (with a `TF_LIMA_NAME_PREFIX` env fallback) prepended to the
  `name` of every managed instance to form the real Lima instance name; disk,
  network, and snapshot names are never prefixed. The provider applies the
  prefix — Lima and the domain services always see real names while
  configuration and state keep the logical name — and strips it on import so
  the recorded `name` matches the configuration and imports round-trip
  (finding F38; plan: `docs/superpowers/plans/2026-12-10-audit.md`).
- **Per-resource `timeouts` blocks** — every managed resource accepts a
  `timeouts` block (`create`, `read`, `update`, `delete`) that overrides the
  timeout for that operation, with a provider-level `default_timeout`
  attribute as the middle tier (precedence: resource block > provider default
  > built-in per-operation default) (finding F31; plan:
  `docs/superpowers/plans/2026-12-10-audit.md`).
- **Normalized status vocabulary** — `lima_instance` exposes a normalized
  `status` (`running`/`stopped`/`creating`/`broken`/`unknown`) with the raw
  Lima value preserved in `raw_status`, so a status a newer Lima introduces
  degrades gracefully instead of breaking a refresh; existence polling on a
  broken instance aborts with a dedicated diagnostic instead of spinning to
  the timeout (finding F30; plan:
  `docs/superpowers/plans/2026-12-10-audit.md`).
- **`config_hash` computed attribute** — `lima_instance` exposes the SHA-256
  hash of the resolved deterministic Lima configuration, making config drift
  visible: recorded on create (including partial-create recovery) and on
  successful in-place edits, carried forward across no-edit updates and reads
  (finding F14; plan: `docs/superpowers/plans/2026-12-10-audit.md`).
- **Audit remediation 2026-12-10** — 38 validated findings (0 critical, 14
  medium, 24 low) from the daily repository audit fixed across the provider
  and Lima library: docs accuracy (stale ROADMAP entries, dead links,
  outdated AGENTS.md/README claims), plan modifiers preserving
  `protected`/`running`, DRY refactors (23× provider guards,
  ListAll*/FromList duplication), plan-time validation (networks exclusivity,
  mode/size/range validators), error-handling hardening, and ROADMAP feature
  work (config_hash, singular data sources, richer import, plan-time
  `limactl validate`, rename wiring) (plan:
  `docs/superpowers/plans/2026-12-10-audit.md`).
- **Audit remediation 2026-12-09** — 42 validated findings fixed across the
  provider and Lima library: lossless disk size parsing/formatting
  (`ParseSize`/`FormatSize`), non-destructive replace on null transitions,
  in-place-edit parity with `limactl edit`, docs/examples correctness, and
  DRY cleanups (plan: `docs/superpowers/plans/2026-12-09-audit.md`).
- **Audit remediation 2026-12-08** — 42 validated findings from the daily
  repository audit fixed across the provider and Lima library: explicit
  provider `environment` wins over inherited env in `LocalTransport.Run`,
  `minLimactlVersion` raised to 2.3.0 for snapshot flags, stop-instance
  timeout, structured not-found errors, README/CONTRIBUTING/AGENTS.md version
  and target sync, dead-code and one-line-wrapper cleanup, disk
  `actual_format` + `source` import, instance autostart flags +
  `ssh_user`/`lima_version`, network-mode validation, stop `--force` retry,
  socket-path validation on create/clone, provider `environment` attribute
  end-to-end (incl. remote hosts), and SRP/DRY refactors (unified
  declared-vs-live comparison, shared fake-command builder).
- **Template discovery and pinning** — the `lima_templates` data source
  lists the host's template catalogue (remote-host aware) with moving-target
  classification: a bare name like `ubuntu` is flagged when a public
  versioned sibling (`ubuntu-24.04`) exists, with `name_prefix` and
  `include_internal` filters. Plan-time validation of `lima_instance`
  templates fails fast on a missing template (error naming the
  `lima_templates` remedy), warns on moving targets listing their pinned
  siblings, and checks local template paths for existence — best-effort,
  every unreadable input skips silently. Known heuristic misses
  (archlinux, ubuntu-lts, opensuse — no versioned siblings) are documented
  in the design.
- **`RestartAfterEditError`** — the edit orchestration (stop → edit → restore
  power) now keeps power-state truthfulness. A failed restart after an applied
  edit records truthful state (the applied config values + `running=false` +
  best-effort refresh) with a dedicated "Instance Updated but Restart Failed"
  error — the next apply converges without re-editing and `tofu destroy` works.
  A failed edit best-effort restores the VM's original power state, with the
  error detail saying whether power was restored, degraded, or could not be.
  No domain sentinel: the flow is resource-local.
- **Partial create recovery** — a post-create failure no longer orphans the
  VM: `ErrPostCreateFailure` (domain sentinel, dual-`%w` wrapped by the
  service around protect/autostart) marks the failure, and the resource
  records the instance in state with `running=false` plus a best-effort
  refresh, alongside an explanatory error ("Instance Created but Post-Create
  Step Failed") naming both remedies — `tofu destroy` cleans it up and the
  next apply converges via the normal Update path. A failed start after a
  successful create recovers the same way. Plain create failures (including
  already-exists) stay stateless: an externally-created instance never
  enters state, so a future destroy cannot delete someone else's VM.
- **In-place edits for `mounts`, `port_forwards`, `additional_disks`** — the
  marquee service gap, closed. These lists are no longer `RequiresReplace`:
  edits flow through `limactl edit` override flags plus `--set` yq
  expressions (`SetExpressions` on `ResolvedConfig`, built by
  `buildSetExpressions`). Edit semantics match the reference: identity-based
  matching (normalized mount location; guest socket/port/range for forwards;
  disk name), template contributions preserved across `--set` (which
  replaces whole lists), deduped merges, and a no-op guard. Includes **drift
  reconciliation**: Read reconciles declared entries against the live config
  (Running/Stopped only, silent-skip on every failure mode, template
  expressions untouched), turning out-of-Terraform changes into ordinary
  plan diffs. Fresh-create equivalence and the Lima-side mechanics are
  covered by service-level acceptance tests.
- **Examples validation in CI** — new `examples` job runs `tofu fmt -check`
  + `tofu validate` over every `examples/*/` dir on every push/PR, against
  the provider built in-job via `dev_overrides` (`motim/lima`). No `tofu
  init`: with dev overrides the binary is used directly and init fails for
  a provider not published in the registry (tofu warns to skip it);
  validated locally against OpenTofu v1.13.11.
- **Dedicated SSH diagnostics** — `ErrSSHTransport` and
  `ErrRemoteLimactlNotFound` moved to `internal/domain` (lima keeps aliases);
  a central `serviceError` renderer gives every resource service-error site
  dedicated summaries with actionable remedies ("SSH Transport Error",
  "Remote limactl Not Found" with the `limactl_path` fix). Covers instance
  create/start/protection/autostart/power/edit, disk create/resize, network
  create, snapshot create/read/delete/import, and the shared Read/Delete
  helpers. Config-decode, import-ID, and host-resolution errors keep their
  own remedies; data sources out of scope.
- **Degraded-start tolerance** — when `limactl start` exits non-zero while
  the instance is actually running (`fatal: degraded` and friends), the apply
  continues with an "Instance Started in Degraded State" warning instead of
  failing. Covers all three start paths (create, power-state update,
  post-edit restore); a failed re-inspection keeps the original error.
- **Disk grow-only** — plan-time modifier on `lima_disk.size` and
  `lima_instance.disk` blocking shrink (`Size Cannot Shrink` error naming
  both sizes and the recreate remedy); growth and equality pass through,
  unknown/null transitions and malformed sizes are skipped (apply-time
  parsers report those). The CLI-side `ErrDiskShrink` refusal stays as
  backstop.
- **Environment-driven provider configuration** — provider attributes fall
  back to `TF_LIMA_LIMACTL_PATH`, `TF_LIMA_SSH_PATH`,
  `TF_LIMA_TIMEOUT_SECONDS`, `TF_LIMA_START_TIMEOUT_SECONDS`, and Lima's own
  `LIMA_HOME` (local host default only; remote hosts keep their remote-side
  default). Precedence: attribute > env > default; empty env counts as unset;
  malformed numeric env values fail Configure with a diagnostic naming the
  variable. Behavior change: a user-configured `LIMA_HOME` is now honored
  instead of being silently overridden by `~/.lima`.
- **Remote Lima hosts over SSH (multi-host)** — one provider config managing
  N hosts: the implicit `local` plus declared remotes in the `hosts` provider
  attribute (`host`, `user`, `port`, `identity_file`, `limactl_path`,
  `lima_home`), with `ssh_path` for the SSH binary. Per-resource and
  per-data-source `host` attribute (defaults to `local`; changing it replaces
  the resource); SSH transport beneath the Controller (`LocalTransport` /
  `SSHTransport` with `BatchMode=yes` and a discovery probe chain); lazy
  per-host `limactl` resolution + version check for local and remote;
  `lima_hosts` data source (`.names`, `.remote_names`) driving `for_each`
  fleets without hardcoded names; host-qualified IDs (`<host>/<name>`;
  snapshot import `<host>/<instance>/<tag>`); `ErrSSHTransport` error class.
  Security delegates entirely to the user's SSH config.
- **`lima_snapshot` resource** — declarative snapshots via `limactl snapshot
  create` / `delete`; plan-time warning when the target instance runs on the
  `vz` backend (no snapshot support); tag→ID resolution that picks the newest
  duplicate tag and fails as ambiguous when timestamps are absent; qemu with
  qcow2 is the supported backend. Restore (`snapshot apply`) is an operational
  action and is deliberately not modeled.
- **Example expansions** — `examples/basic`, `mounts`, `provisioning`,
  `data-sources`, `disks`, `snapshot`, `k8s`, and `multi-host`, each a
  self-contained subdirectory validated with `tofu validate` against the
  locally built provider.
- **Registry documentation pipeline** — `tfplugindocs` pinned as a Go tool
  dependency, hand-written `templates/index.md.tmpl`, `make docs` /
  `make docs-check` anti-drift targets, `terraform-registry-manifest.json`,
  and the generated `docs/` tree.
- **CI workflow** — `.github/workflows/ci.yaml`: lint + unit on every push/PR
  (ubuntu-latest), acceptance tests weekly and on manual dispatch (macOS,
  `brew install lima qemu`).
- **`running` attribute** — declarative VM start/stop independent of
  `autostart`; `on_create` runs against a booted guest; drift detection via
  refresh. In-place edits on a running instance are orchestrated
  stop → edit → restore, because `limactl edit` refuses running instances.
- **`lifecycle_command`** — `on_create` / `on_update` guest commands, executed
  through `ExecInInstance`.
- **`clone_from`** — create an instance from an existing one (`limactl clone`).
- **Typed instance attributes** — typed schema attributes with examples in the
  root provider.
- **Hermetic acceptance tests** — per-test Lima homes; acceptance runs never
  touch `~/.lima`.
- **100% unit-test coverage** across `internal/` with fakes (no real Lima).
- **Interface-only modules** — all packages depend on `internal/domain`
  interfaces; `main.go` is the composition root.
- **Socket path validation** — plan-time check for UNIX_PATH_MAX=104 limit,
  actionable error with character-count and suggested fix.
- **Error redaction** — sensitive env keys (TOKEN, SECRET, PASSWORD, KEY, etc.)
  are redacted in CLI arguments before logging.
- **GoReleaser configuration** — `.goreleaser.yaml` for release builds.
- **Org documentation** — SECURITY.md, CONTRIBUTING.md, CODE_OF_CONDUCT.md.
- **Service layer** — timeout-wrapped operations, keyed mutex for
  concurrency, wait-for-absence polling on delete.
- **KeyedMutex** — ordered locking (home → instance → disk) with shared
  setup guard for SSH keypair race.
- **Configurable polling** — exponential backoff with configurable options.
- **Data sources** — `lima_host`, `lima_instances`, `lima_disks`,
  `lima_networks`.
- **Provider config** — 4 attributes (`limactl_path`, `lima_home`,
  `timeout_seconds`, `start_timeout_seconds`).
- **`config`** — YAML overlay fragment merge for Lima options without
  dedicated CLI flags.
- **`lima_network` resource and datasource** — manage Lima host networks.
- **Mount and port forward merging** — preserve template-contributed entries
  during in-place edits.
- **Template verification** — `limactl template copy --fill` to compare disk
  images on import and update.
- **YAML render layer** — `HashDocument()` for config hash, template/raw
  config resolution, and overlay merge in the ConfigRouter.
- **Nested typed blocks** — `mounts`, `port_forwards`, `provision` as
  `ListNestedAttribute` instead of string lists.
- **`provision` support** — Lima provisioning scripts with mode, script,
  and rerun_token.
- **`protect` writeable** — toggle deletion protection at resource level.

## Out of scope

Not part of the provider's scope at the moment; may be revisited and brought
into scope later.

- **Kubernetes / Docker convenience resources** — better served by existing
  providers pointed at a Lima instance.
- **Cluster orchestration** — out of scope for a provider whose job is one VM
  at a time.
- **Curated template marketplace (catalog as a product)** — provider-maintained
  name→source mapping with version pinning (e.g. `data "lima_template"`
  resolving a logical name + version to a pinned source). Deferred: the
  curation/product complexity is not embraced now; discovery and pinning
  guidance (Next) cover the user value.

## Explicitly never

- Writing to files under `LIMA_HOME` without going through `limactl`
- Reading Lima's internal files — including `_config/user` and `vz-identifier`
- Importing Lima's internal Go packages
- Driving QEMU or Virtualization.framework directly, or bypassing `limactl` for VM
  lifecycle. SSH is used **only** as a transport to invoke `limactl` on a remote
  host (multi-host design) — never to manage a guest VM directly or bypass `limactl`.
- Parsing human-oriented CLI output when machine-readable form exists
- Silently removing a user's deletion protection
- Adding nolint directives — all lint checks must pass