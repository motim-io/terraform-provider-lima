# Roadmap execution plan — CI, registry docs, examples, lima_snapshot

Executes ROADMAP.md priorities 1–3 plus Next item 1 (`lima_snapshot`),
per operator decision 2026-12-07. Items "Next 2–3" (remote SSH hosts, template
marketplace) and everything in "Later" stay out of scope.

## Phase 1 — CI workflow (ROADMAP priority 1)

- [x] `.github/workflows/ci.yaml` (`.yaml` because `.gitignore` whitelists `*.yaml`, not `*.yml`):
  - `lint` + `unit` jobs on every push/PR (ubuntu-latest; unit tests are fake-based, no Lima needed):
    - `actions/checkout@v5`, `actions/setup-go@v6` (`go-version-file: go.mod`),
      `golangci/golangci-lint-action@v9` pinned to `v2.15.0` (matches `mise.toml`),
    - `make test_unit` (race + coverage, `TF_TEST_TARGET=unit`).
  - `acc` job on macOS, scheduled weekly + `workflow_dispatch` only:
    - `brew install lima qemu` (qemu needed by snapshot acceptance tests; others skip gracefully),
    - `make test_acc`.
- [x] `.gitignore`: add `!.github/` and `!.github/**/` (inverted whitelist blocks re-inclusion otherwise).
- [x] AGENTS.md gotcha list: mention `.github/` in the tracked-patterns line.
- Commit: `ci: add GitHub Actions workflow (lint + unit on push, acceptance weekly)`.

## Phase 2 — `lima_snapshot` resource (ROADMAP Next 1)

Design (verified against `external/lima-source`):

- `limactl snapshot` CLI: `create INSTANCE --tag`, `delete INSTANCE --id|--tag`,
  `list INSTANCE --json` (JSONL of `{id, tag, createdAt}`), `apply INSTANCE --id|--tag`.
- Backend support: **vz returns `unimplemented`** for all four operations; qemu works
  (qcow2 only — raw disks fail); krunkit requires a stopped instance. No host-level
  capability flag exists → plan-time warning derives from the instance's `vmType`.
- Restore (`snapshot apply`) is an operational action, not declarative state — not modeled.

Resource model:

```hcl
resource "lima_snapshot" "before_upgrade" {
  instance = lima_instance.worker.name   # Required, Replace
  tag      = "before-upgrade"            # Required, Replace
}
# Computed: id (Lima/qcow2 snapshot ID), created_at (RFC3339)
```

- [x] `internal/domain/types.go`: `Snapshot{ID, Tag, CreatedAt *time.Time}` (JSONL mirror).
- [x] `internal/domain/errors.go`: `ErrSnapshotNotFound`, `ErrSnapshotTagAmbiguous`.
- [x] `internal/domain/interfaces.go`: `SnapshotService` (Create/Delete/List/FindSnapshotByTag);
      add to `Client` composite.
- [x] `internal/lima/errors.go`: `ErrSnapshotUnsupported` (mapped from "unimplemented" reason).
- [x] `internal/lima/limactl_snapshot.go`: Controller `CreateSnapshot` / `DeleteSnapshot` /
      `ListSnapshots` (JSONL via `helpers.ParseJSONLines`).
- [x] `internal/lima/service.go`: `CLISnapshotOperations` slice + `SnapshotService` methods
      (timeout, keyed lock on instance, error mapping; `FindSnapshotByTag` resolution with
      ambiguity → newest `CreatedAt` wins, all-nil → `ErrSnapshotTagAmbiguous`).
- [x] `internal/lima/types.go`: re-exports.
- [x] `internal/provider`: `Client.Snapshot` field, `main.go` wiring, constants (`tag`,
      `created_at`), `SnapshotModel`, `resource_snapshot.go` (CRUD + import `instance/tag`
      + **ModifyPlan warning** when instance `vmType == vz` and a create is planned).
- [x] Register in `provider.Resources()`.
- [x] Unit tests: lima (fake command + service) and provider (fake services), 100% coverage.
- [x] Acceptance test: `internal/lima/limactl_snapshot_acc_test.go` — qemu instance in
      per-test home; skip gracefully unless `qemu-img` + `qemu-system-<arch>` exist.
- [x] Example `examples/snapshot/main.tf` (phase 3 batch).
- Commit(s): domain+lima layer; provider layer; acc + docs.

## Phase 3 — Example expansions (ROADMAP priority 3)

Each example lives in its own subdirectory (`examples/<name>/main.tf`) so every
example is self-contained and independently `tofu validate`-able; flat files in
one directory would duplicate `terraform`/`provider` blocks.

- [x] `examples/basic/main.tf` — minimal instance + SSH outputs.
- [x] `examples/mounts/main.tf` — mounts + port_forwards.
- [x] `examples/provisioning/main.tf` — provision steps (script + file + data modes) + probes.
- [x] `examples/data-sources/main.tf` — `lima_host`, `lima_instances`, `lima_disks`, `lima_networks`.
- [x] `examples/disks/main.tf` — `lima_disk` create/resize + `additional_disks` attachment.
- [x] `examples/snapshot/main.tf` — `lima_snapshot` on a qemu instance (vz caveat documented).
- [x] Validate with `tofu validate` against the locally built provider (dev_overrides).
- Commit: `docs: expand examples (basic, mounts, provisioning, data sources, disks, snapshot)`.

## Phase 4 — Registry documentation (ROADMAP priority 2)

Publication itself needs a maintainer account + release tag — everything else is automated:

- [x] `go.mod`: `tool github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs` (pinned,
      same pattern as the reference provider).
- [x] `templates/index.md.tmpl` — hand-written narrative (usage, provider config, snapshot
      caveat); resource/data-source pages generated from schema defaults.
- [x] `Makefile`: `docs` + `docs-check` targets (reference-provider pattern).
- [x] `terraform-registry-manifest.json` (`protocol_versions: ["6.0"]`).
- [x] Generate and commit `docs/` (resources/, data-sources/, index.md).
- [x] ROADMAP: mark priority 2 as "ready to publish" with the human steps listed.
- Commit: `docs: add terraform-plugin-docs generation, registry manifest, generated docs`.

## Phase 5 — Wrap-up

- [x] ROADMAP.md: move CI, docs (partially), examples, `lima_snapshot` to Done.
- [x] README.md: add `lima_snapshot` to the resources table.
- [x] `make lint` + `make test_unit` (100% combined coverage) + `make build` green.
- [x] Commit doc sync.

## Out of scope (explicit)

- Registry publication execution (account + tags — human step).
- Next 2 (remote SSH hosts) and Next 3 (template marketplace) — ROADMAP defers them.
- All "Later" items, including reference-provider orphans.
- `snapshot apply` (restore) — operational, not declarative.
