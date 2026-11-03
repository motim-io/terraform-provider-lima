# Roadmap

Deliberately **out of scope for 0.1**. Each entry states why it was excluded,
so the boundary is a decision rather than an omission.

## Current priorities

### 1. Test suite and CI

Zero unit tests exist today. The acceptance tests spin up real VMs (minutes),
but there is no fast feedback loop. A `FakeLimactl` test double, unit tests
for the Lima CLI layer, and CI workflows are the highest-value work to enable
safe, fast iteration.

### 2. Terraform Registry documentation

No registry documentation exists. `terraform-plugin-docs` generation from
schema + templates, plus `make docs` / `make docs-check`, would make the
provider discoverable and usable by consumers.

### 3. Example expansions

Only one example exists (`k0s-manual`). More examples would help users
discover features: basic instance, mounts, port forwards, provisioning,
data sources, and disk operations.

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

- **Socket path validation** — plan-time check for UNIX_PATH_MAX=104 limit,
  actionable error with character-count and suggested fix.
- **Error redaction** — sensitive env keys (TOKEN, SECRET, PASSWORD, KEY, etc.)
  are redacted in CLI arguments before logging.
- **GoReleaser configuration** — `.goreleaser.yml` for release builds.
- **Org documentation** — SECURITY.md, CONTRIBUTING.md, CODE_OF_CONDUCT.md.
- **Cross-attribute validation** — `ValidateConfig` detects duplicate mounts,
  duplicate port forwards, mutual exclusion of template/raw_config, plain mode
  warnings, known value warnings.
- **RestartAfterEditError** — dedicated error when config was applied but
  restart failed; state is preserved with informative message.
- **Partial create recovery** — if create succeeds but start fails, the
  instance is kept in state instead of being deleted.
- **Service layer** — timeout-wrapped operations, keyed mutex for
  concurrency, wait-for-absence polling on delete.
- **KeyedMutex** — ordered locking (home → instance → disk) with shared
  setup guard for SSH keypair race.
- **Configurable polling** — exponential backoff with configurable options.
- **`lima_host` and `lima_instances` datasources** — report host info and
  list all instances.
- **Provider config** — 5 attributes (`limactl_path`, `home`, `name_prefix`,
  `environment`, `default_timeout`) with env var fallbacks.
- **`config_overrides`** — YAML fragment merge for Lima options without
  dedicated CLI flags.
- **`lima_network` resource and datasource** — manage Lima host networks.
- **Mount and port forward merging** — preserve template-contributed entries
  during in-place edits.
- **Template verification** — `limactl template copy --fill` to compare disk
  images on import and update.
- **Instance rename** — `IsNameChanged()` plan modifier avoids replace on
  name change; uses `limactl rename` for in-place update.
- **Disk grow-only** — `DiskGrowOnly` plan modifier blocks shrink at plan time.
- **YAML render layer** — `HashDocument()` for config hash, `PlainMode()`
  detection, `ValidateYAML()` for config attributes.
- **Nested typed blocks** — `mounts`, `port_forwards`, `provisions` as
  `ListNestedAttribute` instead of string lists.
- **`provisions` support** — Lima provisioning scripts with mode, script,
  and rerun_token.
- **`protect` writeable** — toggle deletion protection at resource level.
- **`actual_format`** — distinguishes requested from actual disk format.

## Later

| Capability | Why not now |
| ---------- | ----------- |
| Instance cloning | `limactl clone` exists, but the resulting resource's relationship to its source is not obvious in Terraform's model. |
| Guest command execution | Effectively a provisioner that runs on every apply, which the design rules out. |
| Kubernetes / Docker convenience resources | Better served by existing providers pointed at a Lima instance. |
| Cluster orchestration | Out of scope for a provider whose job is one VM at a time. |

## Explicitly never

- Writing to files under `LIMA_HOME` without going through `limactl`
- Reading Lima's internal files — including `_config/user` and `vz-identifier`
- Importing Lima's internal Go packages
- Driving QEMU, Virtualization.framework or SSH directly
- Parsing human-oriented CLI output when machine-readable form exists
- Silently removing a user's deletion protection
- Adding nolint directives — all lint checks must pass
