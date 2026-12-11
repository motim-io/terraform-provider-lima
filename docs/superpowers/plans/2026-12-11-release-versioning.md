# Release & Versioning Implementation Plan

> **For agentic workers:** implement via the SDD loop (methodology in the
> `subagent-driven-development` skill) — a fresh **Orca implementer worker** per task,
> a fresh task reviewer after each task, and a whole-branch review at the end. Native
> execution is never used (AGENTS.md operator ruling); Orca workers are the execution
> mechanism. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add semantic versioning + automated releases: semantic-release derives the
version from conventional commits; GoReleaser builds and publishes multi-platform
`terraform-provider-lima` binaries as a GitHub Release; the first release is deliberate
(**v0.1.0**).

**Architecture:** semantic-release (Node) is the version brain —
`@semantic-release/commit-analyzer` (angular preset) computes the next version;
`@semantic-release/exec` invokes `goreleaser release`. GoReleaser is the build/release
muscle — it builds the provider for the platform matrix and owns the GitHub Release. A
`release.yaml` workflow (workflow_dispatch initially) runs both on `master`. Nothing
commits to `master` (branch-protected): semantic-release pushes only the tag; the
changelog lives in the release notes.

**Tech Stack:** GoReleaser v2, semantic-release (Node, angular preset), GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-11-release-versioning-design.md`

## Global Constraints

- `master` is branch-protected (PR-only). The release flow must NEVER push a commit to
  `master`. Tag pushes and GitHub Release creation are allowed.
- Omit BOTH `@semantic-release/git` and `@semantic-release/github`. GoReleaser owns the
  GitHub Release.
- Commit messages: strict Conventional Commits (AGENTS.md); no AI trailers, no
  `Co-Authored-By`.
- Go toolchain: use the go.mod-pinned Go (1.27.5, from the parallel govulncheck bump).
- First release must be exactly **v0.1.0**, triggered deliberately via `workflow_dispatch`
  — never by the promotion merge.
- `release:`/`merge:` commit types are invisible to versioning; add NO releaseRules for
  them.
- No `//nolint:`; `make lint` must stay green.

## Review Focus

- A docs/chore-only promotion must produce NO release (semantic-release exits cleanly, no
  tag/release). → pinned by Task 1 dry-run + Task 2 workflow logic.
- The promotion merge must NOT auto-release. → pinned by Task 2 (workflow_dispatch-only
  trigger).
- The first release must compute to exactly v0.1.0 — verify, don't assume. → pinned by
  Task 1 Step 4.
- The release flow must never attempt a changelog commit/push to `master`. → pinned by
  Task 1 (omit `@semantic-release/git`) + reviewer gate.
- goreleaser must emit every required platform archive + a checksum file. → pinned by
  Task 1 Step 5 snapshot build.

---

### Task 1: Release tooling config (`.goreleaser.yaml` + `.releaserc.json`)

**Files:**
- Create: `.goreleaser.yaml`
- Create: `.releaserc.json`

**Interfaces:**
- Consumes: nothing (first task).
- Produces: `.goreleaser.yaml` + `.releaserc.json`, consumed by Task 2's workflow. The
  semantic-release `publishCmd` invokes `goreleaser release --release-notes <file> --clean`.

**Note:** goreleaser and semantic-release are not in the repo toolchain yet. For local
validation install them ad hoc (`go install github.com/goreleaser/goreleaser/v2@latest`;
`npx semantic-release`). Do NOT add them to `mise.toml`/`go.mod` unless a step requires it.

- [ ] **Step 1: Create `.goreleaser.yaml`** (GoReleaser v2 schema) so that:
  - `builds`: one build, `binary: terraform-provider-lima`, `main: .`,
    `ldflags: ["-X main.version={{.Version}}"]`, `goos: [linux, darwin, windows]`,
    `goarch: [amd64, arm64]`, with an `ignore` for `windows/arm64` → matrix is exactly
    linux/{amd64,arm64}, darwin/{amd64,arm64}, windows/amd64.
  - `archives`: `format: zip` (registry-friendly), `name_template` producing
    `terraform-provider-lima_<version>_<os>_<arch>` (Terraform registry naming).
  - `checksum`: `name_template: checksums.txt`.
  - `release`: enabled — GoReleaser creates the GitHub Release and uploads the assets.
  - `changelog`: disable GoReleaser's own changelog (semantic-release supplies the notes
    via `--release-notes`).

- [ ] **Step 2: Validate `.goreleaser.yaml`** — Run: `goreleaser check`.
  Expected: no errors.

- [ ] **Step 3: Create `.releaserc.json`** so that:
  - `branches: ["master"]` (release from master).
  - `plugins`: `@semantic-release/commit-analyzer` (angular preset is the default — add
    NO releaseRules), `@semantic-release/release-notes-generator`, and
    `@semantic-release/exec` whose `publishCmd` writes `${nextRelease.notes}` to a temp
    file and runs `goreleaser release --release-notes <file> --clean` (the GoReleaser
    cookbook pattern).
  - Do NOT include `@semantic-release/git` or `@semantic-release/github`.

- [ ] **Step 4: Verify the first-release version is exactly v0.1.0** — Run:
  `npx semantic-release --dry-run` (add `--no-ci`/`--debug` as needed) in the worktree.
  Expected: computed next version **0.1.0** (no tags exist; feat/fix history). If it
  computes anything else (e.g. 1.0.0), add the seeding mechanism the builder determines
  (e.g. an initial-version baseline) and re-verify until it is exactly 0.1.0. Record the
  mechanism chosen in the commit body. If semantic-release refuses to run locally, verify
  the computation by reasoning over the commit-analyzer + no-tag baseline and note it.

- [ ] **Step 5: Dry-run the build** — Run:
  `goreleaser release --snapshot --skip-publish --clean`. Expected: builds all 5 platform
  archives + `checksums.txt` under `dist/`, publishes nothing.

- [ ] **Step 6: Commit** — `git add .goreleaser.yaml .releaserc.json` + Conventional
  Commit (e.g. `build(repo): add goreleaser and semantic-release config`), body noting the
  v0.1.0 seeding mechanism.

---

### Task 2: Release workflow + stale-comment cleanup

**Files:**
- Create: `.github/workflows/release.yaml`
- Modify: `.github/workflows/security.yaml` (header comment)
- Modify: `.github/workflows/compat.yaml` (header comment)

**Interfaces:**
- Consumes: `.goreleaser.yaml` + `.releaserc.json` (Task 1).
- Produces: the release workflow the operator triggers via `workflow_dispatch` after the
  promotion.

- [ ] **Step 1: Create `.github/workflows/release.yaml`** so that:
  - `on: workflow_dispatch` ONLY — no `push` trigger yet (the promotion must not
    auto-release; the operator enables `push: [master]` after the first release).
  - `permissions: contents: write` (tag + release).
  - Job on `ubuntu-latest` with `fetch-depth: 0` checkout (full history for analysis).
  - `actions/setup-node` (semantic-release) + `actions/setup-go` with
    `go-version-file: go.mod`.
  - Install GoReleaser (official `goreleaser/goreleaser-action` or `go install`).
  - Step: run `npx semantic-release` with `GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}`
    exported so goreleaser (invoked by the exec plugin) can create the release.
  - Match repo action-version style: `security.yaml` pins SHAs, `ci.yaml` uses tags — for
    new actions follow `ci.yaml`'s tag style.

- [ ] **Step 2: Validate the workflow** — Run: `actionlint .github/workflows/release.yaml`
  (install actionlint if absent); if unavailable, confirm the YAML parses and review
  carefully. Expected: no errors.

- [ ] **Step 3: Refresh stale "dormant" comments** in `security.yaml` and `compat.yaml` —
  the repo is now live; reword the "dormant until the repository is live / not yet
  published" notes to state the workflows are active. Comment-only change.

- [ ] **Step 4: Commit** — Conventional Commit (e.g.
  `ci(repo): add release workflow and refresh dormant-workflow comments`), body noting the
  workflow_dispatch gating.

---

### Task 3: Makefile VERSION derivation

**Files:**
- Modify: `Makefile:2` (`VERSION := 0.1.0`)

**Interfaces:**
- Consumes: nothing.
- Produces: `VERSION` derived from the nearest git tag (fallback `0.1.0`), used by
  `build`/`install`.

- [ ] **Step 1: Change `VERSION`** to derive from the nearest tag with a fallback:
  `VERSION ?= $(shell git describe --tags --abbrev=0 2>/dev/null || echo 0.1.0)`. Keep
  `build`/`install` working unchanged.

- [ ] **Step 2: Validate** — Run: `make build && make install && make lint`. Expected: all
  pass; with no tags present VERSION resolves to `0.1.0`. (Optionally create a throwaway
  tag to confirm the `git describe` derivation, then delete it.)

- [ ] **Step 3: Commit** — Conventional Commit (e.g.
  `build(make): derive VERSION from the nearest git tag`).

---

## Operational follow-up (not a code task)

After this lands on `dev` and is promoted to `master` (PR), the operator:
1. Verifies CI runs on the promotion PR.
2. Pushes the `v0.0.0` baseline tag to `origin/master` (e.g. `git tag v0.0.0
   <master-head-sha> && git push origin v0.0.0`). This is a prerequisite for the
   first release: with no prior tag semantic-release computes FIRST_RELEASE =
   1.0.0, so the first release would be **v1.0.0**; with the `v0.0.0` seed a
   `feat` commit bumps to exactly **v0.1.0**.
3. Manually triggers `release.yaml` via `workflow_dispatch` → first release **v0.1.0**.
4. Once satisfied, enables the `push: [master]` trigger in `release.yaml` for ongoing
   automatic releases.
