# Security Workflow Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add govulncheck locally (standalone value today) plus a dormant GitHub Actions security workflow (CodeQL + dependency review) ready for publication.

**Architecture:** govulncheck is pinned as a mise tool and wrapped by a make target — runnable on the dev host now. The dormant workflow mirrors the reference provider's `security.yml` (prior art in `external/reference-provider/.github/workflows/security.yml`), adapted to this repo's branches, schedule, and SHA-pinned actions.

**Tech Stack:** mise (tool pinning), govulncheck v1.10.0, GitHub Actions (dormant).

**Spec:** `docs/superpowers/specs/2026-12-10-security-workflow-design.md`

## Global Constraints

- Conventional Commits (`type(scope): description`), English, no AI trailers.
- `make lint` stays golangci-lint-only — vulncheck is a separate target, never folded into lint.
- All third-party actions SHA-pinned (stricter than the tag pins in `ci.yaml`; matches the reference provider and lima-source conventions).
- Workflow-level `permissions: {}` with per-job grants (`contents: read`; `security-events: write` only on the CodeQL job).
- Execute in a dedicated worktree per AGENTS.md; finish with `make automation-merge` + `make automation-worktree-remove`.

## Review Focus

- The govulncheck baseline must be clean (exit 0); if it reports findings, STOP and report them to the operator — never suppress or ignore.
- govulncheck v1.10.0 requires Go ≥ 1.26 — mise pins Go 1.27.4, satisfied.
- The dormant workflow must not interact with the live `ci.yaml` (separate file, separate concurrency group).
- dependency-review is pull-request-only (nothing to diff on push or schedule).
- CodeQL's `security-events: write` stays scoped to its own job.

---

### Task 1: local govulncheck

**Files:**
- Modify: `mise.toml` (add `govulncheck = "1.10.0"` under `[tools]`)
- Modify: `Makefile` (new `vulncheck` target near `lint`)

**Interfaces:**
- Consumes: mise toolchain (source of truth for tool versions).
- Produces: `make vulncheck` (runs `govulncheck ./...` through the mise shim).

- [ ] **Step 1: Pin the tool and add the target**

`mise.toml`:

```toml
[tools]
go = "1.27.4"
golangci-lint = "2.15.0"
govulncheck = "1.10.0"
```

Makefile (comment explains why it is separate from lint):

```make
.PHONY: vulncheck
vulncheck: ## Scan for known vulnerabilities (govulncheck)
	@govulncheck ./...
```

- [ ] **Step 2: Install and run**

Run: `mise install govulncheck && make vulncheck`
Expected: exit 0 with no findings (clean baseline). **If findings appear: stop, report them to the operator, and do not commit a suppression** — fixing advisories is out of this item's scope.

- [ ] **Step 3: Commit**

```bash
git add mise.toml Makefile
git commit -m "build(repo): add govulncheck via mise and make vulncheck"
```

---

### Task 2: dormant security workflow

**Files:**
- Create: `.github/workflows/security.yaml`

**Interfaces:**
- Consumes: nothing from Task 1 at runtime (the workflow runs govulncheck via the pinned action, not the make target).
- Produces: dormant workflow (repository not on GitHub; activates automatically on publication).

- [ ] **Step 1: Write the workflow**

Pinned structure (modeled on `external/reference-provider/.github/workflows/security.yml`, adapted):

- `name: security`; triggers: `push` branches `[master]` (paths `**.go`, `go.mod`, `go.sum`, `.github/workflows/security.yaml`), `pull_request` (same paths), `workflow_dispatch`, `schedule: - cron: "30 7 * * 1"` (Mondays 07:30 UTC — one hour after the 06:30 acceptance sweep in `ci.yaml`, so an advisory and a Lima regression do not land in the same digest).
- `permissions: {}` workflow-level; `concurrency: group: security-${{ github.ref }}, cancel-in-progress: true`.
- Job `govulncheck`: `actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1` (`persist-credentials: false`), `actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e # v7.0.0` (`go-version-file: go.mod`, `cache: true`), `golang/govulncheck-action@032d45514ae346b1db93c04b0c90b841c370344f # v1.1.0` (`go-version-file: go.mod`, `repo-checkout: false`). Job permissions: `contents: read`.
- Job `codeql`: same checkout/setup-go pins; `github/codeql-action/init@bce182f857edf1feab116e9795a3393d21977282 # v4` with `languages: go`, `queries: security-extended` (comment: the provider executes a subprocess and writes files a user's configuration names — exactly the shape the extra queries look at); `github/codeql-action/analyze@bce182f857edf1feab116e9795a3393d21977282 # v4` with `category: "/language:go"`. Job permissions: `contents: read`, `security-events: write`.
- Job `dependency-review`: `if: github.event_name == 'pull_request'`; checkout pin; `actions/dependency-review-action@a1d282b36b6f3519aa1f3fc636f609c47dddb294 # v5.0.0` with `fail-on-severity: moderate`, `deny-licenses: GPL-2.0-only, GPL-2.0-or-later, GPL-3.0-only, GPL-3.0-or-later, AGPL-1.0-only, AGPL-3.0-only, AGPL-3.0-or-later, LGPL-2.0-only, LGPL-2.1-only, LGPL-2.1-or-later, LGPL-3.0-only`, `comment-summary-in-pr: on-failure` (comment: MPL-2.0 deliberately absent — file-level copyleft, why the plugin framework can link). Job permissions: `contents: read`.
- Header comment: workflow is dormant until the repository is live on GitHub.

- [ ] **Step 2: Verify**

Run: `python3 -c "import yaml; yaml.safe_load(open('.github/workflows/security.yaml'))"` → no error. Structural review: every action SHA-pinned, permissions scoped, triggers match the pins above.

- [ ] **Step 3: Commit**

```bash
git add .github/workflows/security.yaml
git commit -m "ci(repo): add dormant security workflow (govulncheck, CodeQL, dependency review)"
```