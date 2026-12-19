# Design: SonarQube Cloud analysis + CI coverage triggers

Date: 2026-12-12
Status: proposed (operator design decisions confirmed 2026-12-12)
Roadmap: CI and platform

## Intent

The repo has CI (lint, unit, examples, acceptance) and security scans
(govulncheck, CodeQL, dependency-review), but no hosted code-quality /
coverage analysis. The operator bound the repository to a SonarQube Cloud
project (`motim-io_terraform-provider-lima`) and enabled secretless analysis
(OIDC). This item adds two related CI-coverage changes that ship together:

1. A **SonarQube Cloud analysis job** in `security.yaml` that collects the
   **full** test coverage (`make test` — unit + acceptance with real Lima VMs)
   and runs the analysis — but **only on release pull requests**
   (`dev→staging`, `staging→master`), where full coverage matters most.
2. A **ci.yaml push trigger for `dev`** so `make test_unit` (plus lint and
   examples) runs on commits/merges to the integration branch. Today ci.yaml
   only triggers on `master` push and pull requests, so dev merges get no
   unit-test signal.

The two are separate concerns but one CI-coverage front.

## Goals

- **SonarQube job (`security.yaml`):**
  - Fires only on `pull_request` whose base is `staging` or `master` (release
    PRs). No other trigger reaches it.
  - Runs `make test` (full suite) to produce `.coverage.out` — the combined
    unit+acceptance coverage; the 100% target is defined against `make test`.
  - Secretless OIDC auth: `SonarSource/sonarqube-auth-action` (no stored token)
    + `SonarSource/sonarqube-scan-action`; settings passed via scanner `args`
    (no `sonar-project.properties` — the repo `.gitignore` whitelist does not
    track `.properties`).
  - Coverage wired via `sonar.go.coverage.reportPaths=.coverage.out`.
  - **Report-only** to start (no quality-gate wait); the gate can be added later.
  - Runner `ubuntu-latest`; Go + Lima via mise (mise.toml is the source of
    truth), QEMU via brew (backs acceptance VMs on Linux).
  - `permissions: id-token: write` + `contents: read`; checkout `fetch-depth: 0`
    (full history for analysis relevancy).
- **ci.yaml:** add `dev` to `on.push.branches` → lint + unit (`make test_unit`)
  + examples run on dev merges. The `acc` job stays gated to
    `schedule`/`workflow_dispatch`.

## Non-goals

- Quality-gate enforcement (wait-for-gate) — report-only first.
- Sonar analysis on dev pushes/PRs or on `master` push — release PRs only.
- Running acceptance tests on every dev push — `make test` is release-PR-only;
  dev gets `make test_unit`.
- Changes to the lint chain or the existing security jobs (govulncheck /
  CodeQL / dependency-review).
- A `sonar-project.properties` file (scanner `args` instead).

## Constraints

- **Actions SHA-pinned** in `security.yaml` (repo convention — stricter than
  `ci.yaml`'s tag pins). Reuse the existing `actions/checkout` pin; resolve
  current SHAs for `jdx/mise-action`, `sonarqube-auth-action@v1`,
  `sonarqube-scan-action@v8`.
- Workflow-level `permissions: {}` with per-job grants (`security.yaml`
  convention).
- Secretless OIDC requires: `id-token: write`, the repo bound to the Cloud
  project, and an org admin enabling secretless analysis — **all confirmed by
  the operator**.
- `make test` needs `limactl` (mise) + `qemu` (brew); acceptance VMs run on
  Linux via QEMU.
- Conventional Commits (`type(scope): description`), English, no AI trailers.
- Execute in a dedicated Orca worktree per AGENTS.md; worker-driven (SDD)
  implementation.

## Approaches considered

- **A — Sonar job in `security.yaml`, release-PR-only (recommended):**
  `security.yaml` already triggers on `pull_request`; a job-level
  `if: github.base_ref ∈ {staging, master}` scopes it to release PRs. No
  workflow-trigger change, no side effects on the other security jobs.
- **B — dedicated `sonar.yaml` workflow:** cleaner trigger isolation, but an
  extra workflow file and unnecessary here — `security.yaml` already fires on
  the needed PRs.
- **C — Sonar on every push/PR (incl. dev):** rejected — dev merges are
  frequent and `make test` (real VMs) is heavy; the operator wants full
  coverage only at release boundaries.
- **ci.yaml dev trigger:** adding `dev` to the existing push branches (vs. a
  separate workflow/job) reuses the lint/unit/examples jobs as-is; `acc`
  remains schedule/dispatch-gated.

## Design

- `.github/workflows/security.yaml`: new `sonarqube` job — steps: checkout
  (`fetch-depth: 0`) → mise (go, lima) → brew qemu → `make test` →
  sonarqube-auth-action → sonarqube-scan-action with `args`. `if:` scopes it to
  release PRs. `permissions: id-token: write, contents: read`.
- `.github/workflows/ci.yaml`: `on.push.branches: [master, dev]`.

## Left to the builder

- Exact scanner `args` beyond organization/projectKey/coverage (e.g.
  `sonar.exclusions` if submodules ever land in the checkout). Submodules are
  not needed for the analysis — keep `actions/checkout` default (no submodules)
  so `external/` stays empty.
- Resolving the SHA pins for the new actions.
- Sonar job `timeout-minutes` (`make test` with VMs is slow; the acc job uses
  60).
- Whether `MISE_ENABLE_TOOLS=go,lima` should scope the mise install in the
  Sonar job (the lint job does this; the acc job does not).
