# SonarQube Coverage + CI Dev Trigger Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a SonarQube Cloud analysis job (release PRs only, full `make test` coverage, secretless OIDC) to `security.yaml`, and a `dev` push trigger to `ci.yaml` so lint/unit/examples run on dev merges.

**Architecture:** The Sonar job lives in `security.yaml` (which already triggers on `pull_request`), scoped by a job-level `if:` to release PRs (base `staging`/`master`). It runs the full suite (`make test`) for combined coverage, authenticates via secretless OIDC (`sonarqube-auth-action`), and scans via `sonarqube-scan-action` with settings in `args` (no properties file). The ci.yaml change adds `dev` to the existing push branches, reusing the lint/unit/examples jobs; `acc` stays schedule/dispatch-gated.

**Tech Stack:** GitHub Actions, SonarSource `sonarqube-auth-action` + `sonarqube-scan-action`, mise (go + lima), QEMU (brew), actionlint (validation).

**Spec:** `docs/superpowers/specs/2026-12-12-sonar-coverage-design.md`

## Global Constraints

- Conventional Commits (`type(scope): description`), English, no AI trailers.
- All actions in `security.yaml` SHA-pinned (repo convention — stricter than `ci.yaml`'s tag pins); reuse the existing `actions/checkout` pin.
- Workflow-level `permissions: {}` with per-job grants (`security.yaml` convention).
- Settings via scanner `args` — no `sonar-project.properties` (the `.gitignore` whitelist does not track `.properties`).
- Secretless OIDC: `id-token: write` on the Sonar job; repo bound to the Cloud project + org secretless analysis enabled (operator-confirmed).
- `make test` needs limactl (mise) + qemu (brew); acceptance VMs run on Linux via QEMU.
- Execute in a dedicated Orca worktree per AGENTS.md; worker-driven (SDD) implementation.

## Review Focus

- **Linux acceptance readiness (highest risk):** the Sonar job runs `make test` (unit + acceptance, real Lima VMs) on `ubuntu-latest`. The existing `acc` job runs on `macos-latest` with the comment "Real Lima VMs need macOS". Acceptance tests were validated on Linux (Lima `default` VM, QEMU — `TestAccInstanceStartStop` passes), but the **full** suite on a Linux CI runner must pass before this job is trusted: `make test` uses `-failfast`, so one macOS-specific acceptance test would fail the job and block the scan. Validate `make test` on Linux before relying on the job.
- **Token lifetime:** the ephemeral Sonar token is short-lived (~30 min). The auth step must run right before the scan — **after** the slow `make test` — not before it.
- **SHA pins:** every action in the new job must be SHA-pinned (convention); an unpinned action breaks the `security.yaml` convention.
- **Trigger scoping:** the `if:` must restrict the job to `pull_request` with base `staging`/`master` — it must not run on dev pushes, master pushes, schedule, or dispatch.
- **ci.yaml acc gating:** adding `dev` to push branches must NOT make the `acc` job run on dev (it stays `if: schedule || workflow_dispatch`).
- **Coverage path:** `.coverage.out` (from `make test`) must match `sonar.go.coverage.reportPaths`.

---

### Task 1: ci.yaml dev push trigger

**Files:**
- Modify: `.github/workflows/ci.yaml` (`on.push.branches`, line ~5)

**Interfaces:**
- Consumes: nothing.
- Produces: ci.yaml fires on pushes to `master` and `dev`; lint/unit/examples run on dev merges; `acc` stays schedule/dispatch-gated.

- [ ] **Step 1: Add `dev` to the push branches**

Change the `on.push` block from:

```yaml
on:
  push:
    branches: [master]
```

to:

```yaml
on:
  push:
    branches: [master, dev]
```

No other change. The `acc` job keeps `if: github.event_name == 'schedule' || github.event_name == 'workflow_dispatch'`, so it does not run on dev pushes. The `concurrency` group (`ci-${{ github.ref }}`) already isolates dev runs.

- [ ] **Step 2: Validate with actionlint**

Run: `actionlint .github/workflows/ci.yaml`
Expected: no errors (actionlint v1.7.12 is at `/opt/homebrew/bin/actionlint`).

- [ ] **Step 3: Commit**

```bash
git add .github/workflows/ci.yaml
git commit -m "ci(repo): trigger CI on dev branch pushes"
```

---

### Task 2: SonarQube Cloud analysis job

**Files:**
- Modify: `.github/workflows/security.yaml` (add a `sonarqube` job under `jobs:`)

**Interfaces:**
- Consumes: `mise.toml` (go + lima pinned versions); `.coverage.out` produced by `make test`; the SonarQube Cloud project bound to the repo (operator-confirmed).
- Produces: a `sonarqube` job in `security.yaml`, release-PR-only.

- [ ] **Step 1: Resolve SHA pins for the new actions**

`security.yaml` SHA-pins every action. Resolve the commit SHA each pinned tag points to:
- `jdx/mise-action` tag `v5`
- `SonarSource/sonarqube-auth-action` tag `v1`
- `SonarSource/sonarqube-scan-action` tag `v8`

Method: `git ls-remote https://github.com/<owner>/<repo> 'refs/tags/<tag>'` or `gh api repos/<owner>/<repo>/commits/<tag> --jq .sha`. Confirm these are the current recommended major versions against the SonarQube Cloud GitHub Actions docs. Reuse the existing `actions/checkout` pin already in `security.yaml` (`3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1`).

- [ ] **Step 2: Add the `sonarqube` job**

Append to `jobs:` in `security.yaml` (substitute the SHAs from Step 1):

```yaml
  sonarqube:
    name: SonarQube Cloud
    runs-on: ubuntu-latest
    timeout-minutes: 45
    # Release PRs only (dev→staging, staging→master). make test runs the full
    # suite with real Lima VMs — heavy — so full coverage is collected only at
    # release boundaries, not on every push/PR.
    if: github.event_name == 'pull_request' && (github.base_ref == 'staging' || github.base_ref == 'master')
    permissions:
      id-token: write # lets the job request a GitHub OIDC token
      contents: read
    env:
      # Mise setting (not an action input): install only go + lima here.
      MISE_ENABLE_TOOLS: go,lima
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          fetch-depth: 0 # full history for analysis relevancy
          persist-credentials: false
      # mise.toml is the source of truth: go + lima at the pinned versions.
      - uses: jdx/mise-action@<MISE_SHA> # v5
        with:
          cache_key_prefix: mise-v1-go-lima
      - name: Install QEMU
        run: brew install qemu # backs acceptance VMs on Linux
      - name: Run tests with coverage
        run: make test
      # Secretless OIDC: exchange the GitHub OIDC token for a short-lived,
      # project-scoped SonarQube token. Run right before the scan (the token is
      # short-lived) and after the slow test run.
      - uses: SonarSource/sonarqube-auth-action@<AUTH_SHA> # v1
        id: auth
      - name: SonarQube Scan
        uses: SonarSource/sonarqube-scan-action@<SCAN_SHA> # v8
        with:
          args: >
            -Dsonar.organization=${{ steps.auth.outputs.organization }}
            -Dsonar.projectKey=${{ steps.auth.outputs.project-key }}
            -Dsonar.go.coverage.reportPaths=.coverage.out
```

Builder notes:
- `make test` produces `.coverage.out` (combined unit+acceptance coverage) and needs limactl (mise) + qemu (brew).
- Keep `actions/checkout` default (no submodules) so `external/` stays empty — the analysis does not need the submodules.
- Report-only: do NOT add a quality-gate wait step.
- If `sonarqube-scan-action` needs extra params (e.g. `sonar.sources`, `sonar.exclusions`) or the Go toolchain, add them to `args` — validate against the action's README.
- `timeout-minutes: 45` is a starting point; adjust from observed runtime (the acc job uses 60).

- [ ] **Step 3: Validate with actionlint**

Run: `actionlint .github/workflows/security.yaml`
Expected: no errors.

- [ ] **Step 4: Commit**

```bash
git add .github/workflows/security.yaml
git commit -m "ci(repo): add SonarQube Cloud analysis on release PRs"
```

---

## Pre-merge validation (operator / builder)

Before this branch is trusted on a real release PR, validate that `make test` passes on **Linux** (the Sonar job's runner) — the highest-risk item in Review Focus. Run it in a Lima `default` VM (QEMU) or a Linux environment; if any acceptance test is macOS-specific, address it (or adjust the job) before merging. The ephemeral-token and trigger-scoping behaviors are confirmed by the first release-PR run.
