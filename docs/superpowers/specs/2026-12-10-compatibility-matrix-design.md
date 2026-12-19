# Design: Terraform/OpenTofu version-range compatibility validation

Date: 2026-12-10
Status: proposed
Roadmap: Later → CI and platform

## Intent

The provider claims support for OpenTofu and Terraform, but validation only
ever runs against whatever CLI version the environment happens to have (the
CI `examples` job uses one OpenTofu version). Version-specific breakage
(schema protocol behavior, `dev_overrides` quirks, validate/plan semantics)
would go unnoticed until users report it. This item adds repeatable
version-range validation — locally today, and as a dormant CI matrix once the
repository is live on GitHub.

## Goals

- **Local validation:** a script + make target running the provider against a
  pinned set of CLI versions (OpenTofu and Terraform) via `dev_overrides` —
  `fmt -check` + `validate` over the examples, with a per-version report.
- **Version policy:** latest stable + previous minor of each CLI, pinned in
  one place, updatable via a make target.
- **Dormant CI artifact:** a matrix workflow file ready to run the same
  validation on pull requests once the repository is live (operator approved
  dormant artifacts).

## Non-goals

- Acceptance tests across versions (real VMs; cost) — validation only.
- Runtime behavior or schema changes.
- Wiring the workflow into live CI (repository not on GitHub — the Blocked
  item "Terraform Registry publication" covers that).

## Constraints

- `dev_overrides` requires no init (per `ci.yaml`: validate resolves the
  schema from the dev override without init).
- CLI binaries downloaded from official releases; the dev host is Apple
  Silicon (aarch64 binaries).

## Approaches considered

- **A — shell script + make target + dormant workflow (recommended):**
  matches the repo's make-driven workflow; the workflow reuses the script.
- **B — Go test harness downloading CLIs:** heavier, reinvents what the
  shell does, and `make test_unit` must stay fast and fake-only.
- **C — dormant workflow only, no local path:** leaves the item unusable
  until publication — contradicts the reclassification that made it
  "not blocked".

## Design

- `scripts/compat.sh`: takes a version list, downloads/caches CLI binaries
  under a cache dir, builds the provider (`make build`), writes a
  `dev_overrides` config, runs `fmt -check` + `validate` per example dir per
  version, prints a matrix report.
- Version list pinned in one file (e.g. `scripts/compat-versions.txt`);
  policy: latest stable + previous minor of OpenTofu and Terraform; concrete
  versions resolved at implementation time.
- `make compat` target.
- `.github/workflows/compat.yaml` (dormant): matrix over the version list,
  running the script.

## Left to the builder

- Concrete version list at implementation time.
- Cache location and download mechanics (curl + checksum?).
- Whether the dormant matrix includes macOS runners alongside ubuntu.