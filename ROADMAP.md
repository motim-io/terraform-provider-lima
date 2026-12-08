# Roadmap

Deliberately **out of scope for 0.1**. Each entry states why it was excluded,
so the boundary is a decision rather than an omission.

## Next

### 1. Template discovery and pinning

Reduce the friction of finding and selecting Lima templates, in two stages:

1. **Rich discovery** — a `lima_templates` data source with template
   metadata (built on `limactl info`, which `lima_host` already reads for
   name + location), so users can explore available templates — including
   remote hosts via the multi-host design — without leaving Terraform.
2. **Pinning guidance and validation** — plan-time validation that the
   chosen template exists, plus a warning when a reference is a moving
   target (`template:ubuntu` resolves differently across Lima versions;
   suggest a versioned name like `ubuntu-24.04` or a pinned URL).

Deliberately out of scope: a curated "marketplace" catalog with
provider-maintained name→source mapping and version pinning — see Standing
deferrals below.

## Done

Newest first.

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
  `data-sources`, `disks`, and `snapshot`, each a self-contained subdirectory
  validated with `tofu validate` against the locally built provider.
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
- **Nested typed blocks** — `mounts`, `port_forwards`, `provisions` as
  `ListNestedAttribute` instead of string lists.
- **`provisions` support** — Lima provisioning scripts with mode, script,
  and rerun_token.
- **`protect` writeable** — toggle deletion protection at resource level.

## Later

Grouped gap analysis against `external/reference-provider` (2026-12-07). We
lead on multi-host, snapshots, networks, clone, guest lifecycle commands, and
a richer instance schema; the entries below are the areas where the reference
is ahead, plus deferred platform, process, and multi-host follow-up work.

### Service parity — behavioral

- **In-place edits for `mounts`, `port_forwards`, `additional_disks`** — the
  reference edits these via `limactl edit --set` with merge semantics and an
  acceptance test proving edit ≡ fresh create. Here they are
  `RequiresReplace`: any change destroys and recreates the VM. The largest
  service gap; needs merge machinery, drift handling, and equivalence tests.
- **Drift reconciliation for declared lists** — the reference's Read
  reconciles externally-changed mounts/port-forwards back into state, turning
  drift into an ordinary plan diff. Typed attributes are not reconciled here.
- **Partial create recovery** — keep the instance in state when a post-create
  step (start, protect, autostart) fails, so destroy can clean it up (the
  reference writes best-effort state and explains the leftover in the error).
  Today a failed post-create step errors out and leaves the VM orphaned
  outside state.
- **`RestartAfterEditError`** — dedicated error when config was applied but
  restart failed, with state preserved truthful (`running=false`) and an
  informative message. (Exists in the reference-provider example.)
- **Degraded-start tolerance** — `limactl start` can exit non-zero
  (`fatal: degraded`) while the VM is actually running; the reference
  re-inspects and accepts a running instance with a warning. Here it fails
  the apply.
- **Instance rename** — `limactl rename` for in-place update
  (`IsNameChanged()` plan modifier); the library wrapper (`RenameInstance`)
  already exists, unwired. Note: the reference does **not** have rename
  (they destroy+create) — this is a standalone feature, not a port.
  (Corrects an earlier entry that misattributed it.)

### Service parity — developer experience

- **Plan-time validators** — name shape (regex, 63-char limit), size
  parsing, YAML parsing, port ranges, and `KnownValue` warnings for
  forward-compatible values (vm_type, arch, provisioning mode). The
  reference catches these at `terraform validate` without running Lima; here
  validation is procedural and mostly apply-time.
- **Disk grow-only** — `DiskGrowOnly` plan modifier blocking shrink at plan
  time (the reference enforces at three layers: modifier, service, Lima).
  Here shrink is refused CLI-side only.
- **Cross-attribute validation suite** — duplicate mount locations, duplicate
  port forwards, plain-mode warnings, socket-path budget vs `LIMA_HOME`.
  Some mutual-exclusion checks (template vs images, clone sources) are
  already enforced.
- **`actual_format`** — distinguish requested from actual disk format
  (vz converts qcow2→raw; reading the stored format back would fight the
  config forever).
- **Richer import** — record observed state on import so plans are clean
  afterwards (the reference records start/protect/vm_type/arch/cpus/memory/
  disk and emits a schema-pinned import warning). Here import sets
  id/host/name only; imported instances are largely inert.
- **Singular data sources** — `lima_instance` and `lima_disk` (lookup by
  name); here only list data sources exist.
- **Normalized status vocabulary** — `status` (running/stopped/creating/
  broken/unknown) plus `raw_status`; the broken state should abort polling
  waits with an error.
- **`config_hash` as a computed attribute** — the hash is computed internally
  but not exposed; exposing it makes config drift visible.
- **Dedicated error hints** — disk-in-use errors naming the holding instance,
  already-exists errors suggesting import, per-operation troubleshooting
  hints.
- **Per-resource `timeouts`** — granular create/update/delete/read timeouts
  plus a provider-level default override; here timeouts are global only.
- **`name_prefix`** — provider-level prefix on instance names (validated;
  not applied to disks), stripped on import.
- **Environment-variable configuration** — env fallbacks for provider
  attributes, prefix TBD (`TF_LIMA_*` vs `LIMA_PROVIDER_*`). The reference
  uses `LIMA_PROVIDER_BINARY`, `LIMA_PROVIDER_NAME_PREFIX`,
  `LIMA_PROVIDER_DEFAULT_TIMEOUT` plus Lima's own `LIMA_HOME`, with
  plan-time validation of env-sourced values. We have none.
- **`LIMA_HOME` env fallback** — when `lima_home` is unset, honor Lima's own
  `LIMA_HOME` env var instead of forcing `~/.lima`; today the provider
  overrides a user-configured `LIMA_HOME`. Small fix, surprising behavior.

### CI and platform

- **Examples validation in CI** — `fmt -check` + `tofu validate` /
  `terraform validate` for every example dir; today this is manual.
- **Compatibility matrix** — validate against Terraform and OpenTofu version
  ranges in CI.
- **Security workflow** — govulncheck, CodeQL, dependency review.
- **Docs-accuracy tests** — beyond drift detection: every attribute
  documented, mutability table matches plan modifiers, documented defaults
  match constants.
- **Linux host support** — the current target is macOS, but Lima runs on
  Linux with qemu (the reference runs acceptance tests on ubuntu). Evaluate
  Linux acceptance paths, binary-safety checks, and docs before claiming
  support. (Supersedes the README claim that "Lima itself only runs on
  macOS".)

### Multi-host follow-ups

- **Real remote E2E** — deferred until a real second host exists; today
  coverage is fake-ssh unit tests + local acceptance.
- **Docker sshd transport-integration test** — designed, skipped: no Docker
  on the dev host; the CI ubuntu runner has Docker.
- **Dedicated `ErrSSHTransport` diagnostics** — the sentinel exists and is
  tested, but nothing consumes it yet; remote-connectivity failures could
  render with a dedicated summary.

### Standing deferrals

- **Terraform Registry publication** — deferred by operator. All automation
  is in place (`terraform-plugin-docs`, `make docs`/`docs-check`,
  `terraform-registry-manifest.json`, generated `docs/`, examples); only the
  human steps remain — create the `motim/lima` provider on a registry
  (registry.opentofu.org and registry.terraform.io both return 404) and push
  a release tag.
- **Kubernetes / Docker convenience resources** — better served by existing
  providers pointed at a Lima instance.
- **Cluster orchestration** — out of scope for a provider whose job is one
  VM at a time.
- **Curated template marketplace (catalog as a product)** —
  provider-maintained name→source mapping with version pinning (e.g.
  `data "lima_template"` resolving a logical name + version to a pinned
  source). Deferred: the curation/product complexity is not embraced now;
  discovery and pinning guidance (Next #1) cover the user value.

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