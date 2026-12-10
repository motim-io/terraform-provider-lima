# Design: Security workflow — govulncheck, CodeQL, dependency review

Date: 2026-12-10
Status: proposed
Roadmap: Later → CI and platform

## Intent

The repo has no vulnerability scanning or code analysis. The provider's whole
job is executing a subprocess (`limactl`/`ssh`) and writing files a user's
configuration names — exactly the shape security scanners look at. This item
adds govulncheck (runs locally today, standalone value) plus CodeQL and
dependency review as dormant CI artifacts until the repository is live on
GitHub (operator approved dormant artifacts).

## Goals

- **Local:** govulncheck available via mise + a make target, runnable today.
- **Dormant CI:** `.github/workflows/security.yaml` with three jobs modeled
  on the reference provider's `security.yml` (prior art in
  `external/reference-provider/`):
  - govulncheck (SHA-pinned action, `go-version-file: go.mod`).
  - CodeQL with `security-extended` queries — justified by the subprocess +
    user-named-files shape above.
  - dependency-review: pull requests only; `fail-on-severity: moderate`;
    deny copyleft licenses (GPL/AGPL/LGPL); MPL-2.0 deliberately allowed
    (file-level copyleft — why the plugin framework can link at all).
- Triggers adapted to this repo: push to `master`, pull requests, weekly
  schedule offset from the Monday acceptance sweep.

## Non-goals

- Dependabot config (dependency review diffs manifests on PRs regardless;
  Dependabot can be a follow-up).
- Live CI wiring (repository not on GitHub).
- Changes to the lint chain (`make lint` stays golangci-lint-only).

## Constraints

- Minimal permissions per job (`contents: read`; `security-events: write`
  only for the CodeQL analyze job).
- All third-party actions SHA-pinned (repo convention).
- govulncheck version pinned in `mise.toml` (toolchain source of truth).

## Approaches considered

- **A — local make target + dormant workflow modeled on the reference
  (recommended):** prior art exists and is adapted to this repo's branches
  and triggers.
- **B — fold govulncheck into `make lint`:** slows the lint chain, mixes
  concerns, and the CI lint job pins golangci-lint to match mise.toml —
  untouched.
- **C — workflow only, no local path:** contradicts why the item stayed in
  Later — govulncheck delivers standalone value locally.

## Design

- `mise.toml`: add the govulncheck tool (pinned version).
- `Makefile`: `make vulncheck` target (runs govulncheck over `./...` via
  mise).
- `.github/workflows/security.yaml`: dormant; three jobs as above;
  workflow-level `permissions: {}` with per-job grants.

## Left to the builder

- govulncheck version to pin.
- Schedule slot for the weekly run (offset from the Monday 06:30 UTC
  acceptance sweep).
- Whether CodeQL init needs build-mode customization (Go default build is
  usually fine).