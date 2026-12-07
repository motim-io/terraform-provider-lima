# Roadmap

Deliberately **out of scope for 0.1**. Each entry states why it was excluded,
so the boundary is a decision rather than an omission.

## Current priorities

### 1. CI workflow

Unit tests (100% coverage across `internal/`) and hermetic acceptance tests
(per-test Lima homes) exist, but there is no CI workflow — `.github/workflows`
does not exist. A workflow running `make lint` + `make test_unit` on every push,
and `make test_acc` periodically, is the highest-value remaining work to enable
safe, fast iteration.

### 2. Terraform Registry publication and documentation

The provider is not published yet: `registry.opentofu.org/motim/lima` returns
404. Publishing to the registry, plus `terraform-plugin-docs` generation from
schema + templates and `make docs` / `make docs-check`, would make the provider
discoverable and usable by consumers. Publication is the prerequisite.

### 3. Example expansions

One example exists (`k0s.tf`). More examples would help users discover
features: basic instance, mounts, port forwards, provisioning, data sources,
and disk operations.

## Next, after priorities 1–3

### 1. `lima_snapshot` resource

`limactl snapshot` exists, but its behavior depends on the VM backend and
disk format of a specific instance, with no host-level capability flag to
detect that. A resource that fails at apply on some backends needs a way
to warn at plan time first.

### 2. Remote Lima hosts over SSH

The command adapter is the only layer that would change, but it needs a
transport abstraction beneath it and a security model for remote execution.
Worth doing only once the local provider has seen real use.

### 3. Template marketplace / catalog integration

Automatic template discovery and version pinning would reduce the friction
of finding and selecting Lima templates.

## Done

Newest first.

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

| Capability | Why not now |
| ---------- | ----------- |
| Kubernetes / Docker convenience resources | Better served by existing providers pointed at a Lima instance. |
| Cluster orchestration | Out of scope for a provider whose job is one VM at a time. |
| `RestartAfterEditError` — dedicated error when config was applied but restart failed, state preserved with informative message | Exists in the `external/reference-provider` example; not ported here yet. Evaluate when real demand appears. |
| Partial create recovery — keep the instance in state when a post-create step (start, protect, autostart) fails | Same as above: exists in the reference-provider example, not ported. Today a failed post-create step errors out and leaves the VM orphaned outside state. |
| Instance rename — `IsNameChanged()` plan modifier + `limactl rename` for in-place update | Exists in the reference-provider example; not ported here yet. |
| Disk grow-only — `DiskGrowOnly` plan modifier blocking shrink at plan time | Exists in the reference-provider example; not ported here yet. |
| Cross-attribute validation suite — duplicate mounts, duplicate port forwards, plain-mode warnings, known-value warnings | Exists in the reference-provider example; not ported here yet. Some mutual-exclusion checks (e.g. template vs images) are already enforced. |
| `actual_format` — distinguish requested from actual disk format | Exists in the reference-provider example; not ported here yet. |

## Explicitly never

- Writing to files under `LIMA_HOME` without going through `limactl`
- Reading Lima's internal files — including `_config/user` and `vz-identifier`
- Importing Lima's internal Go packages
- Driving QEMU, Virtualization.framework or SSH directly
- Parsing human-oriented CLI output when machine-readable form exists
- Silently removing a user's deletion protection
- Adding nolint directives — all lint checks must pass