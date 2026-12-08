# Roadmap

Deliberately **out of scope for 0.1**. Each entry states why it was excluded,
so the boundary is a decision rather than an omission.

## Next

### 1. Template marketplace / catalog integration

Automatic template discovery and version pinning would reduce the friction
of finding and selecting Lima templates.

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

| Capability | Why not now |
| ---------- | ----------- |
| Terraform Registry publication | Deferred by operator. All automation is in place (`terraform-plugin-docs`, `make docs`/`docs-check`, `terraform-registry-manifest.json`, generated `docs/`, examples); only the human steps remain — create the `motim/lima` provider on a registry (registry.opentofu.org and registry.terraform.io both return 404) and push a release tag. |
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
- Driving QEMU or Virtualization.framework directly, or bypassing `limactl` for VM
  lifecycle. SSH is used **only** as a transport to invoke `limactl` on a remote
  host (multi-host design) — never to manage a guest VM directly or bypass `limactl`.
- Parsing human-oriented CLI output when machine-readable form exists
- Silently removing a user's deletion protection
- Adding nolint directives — all lint checks must pass