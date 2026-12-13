# Release Candidate Flow (staging) Implementation Plan

> **For agentic workers:** implement via the SDD loop (methodology in the
> `subagent-driven-development` skill) — a fresh **Orca implementer worker** per task,
> a fresh task reviewer after each task, and a whole-branch review at the end. Native
> execution is never used (AGENTS.md operator ruling); Orca workers are the execution
> mechanism. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** add a public beta/rc release channel: a protected `staging` branch publishes
`vX.Y.Z-rc.N` GitHub prereleases via semantic-release's prerelease-branch mechanism;
the `staging → master` promotion cuts the final release; the first release (v0.1.0)
goes through the rc channel.

**Architecture:** semantic-release's prerelease-branch model — `.releaserc.json` gains
`{name: "staging", prerelease: "rc"}`, so every push carrying releasable commits on
`staging` publishes `X.Y.Z-rc.N`; merging `staging → master` promotes the base to the
final `X.Y.Z`. `release.yaml` gains a `push: [staging]` trigger (automatic rc);
`push: [master]` stays gated (operator enables it after the first cycle). GoReleaser
marks rc releases as prereleases via `release.prerelease: auto`. `dev` remains the sole
integration branch; `staging` and `master` become PR-only root branches.

**Tech Stack:** semantic-release (Node), GoReleaser v2, GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-11-release-candidate-flow-design.md`

## Global Constraints

- `master` and `staging` are branch-protected (PR-only). The release flow must NEVER
  push a commit to them directly; local merges into root branches are forbidden
  (AGENTS.md). Tag pushes and GitHub Release creation are allowed.
- `dev` remains the sole integration branch; the worktree workflow is unchanged.
- The prerelease identifier is exactly `rc` (tags `vX.Y.Z-rc.N`); NO custom tagFormat.
- Omit BOTH `@semantic-release/git` and `@semantic-release/github` (existing decision —
  GoReleaser owns the GitHub Release); plugins stay identical to today's
  `.releaserc.json`.
- Commit messages: strict Conventional Commits (AGENTS.md); no AI trailers, no
  `Co-Authored-By`.
- `release:`/`merge:` commit types are invisible to versioning; add NO releaseRules.
- goreleaser/semantic-release are NOT added to `mise.toml`/`go.mod` — ad hoc local
  validation only (`npx semantic-release`, `go install` goreleaser if needed).
- No Go code changes are expected; `make lint` must stay green.

## Review Focus

- A docs/chore-only merge into `staging` must produce NO rc release (semantic-release
  exits cleanly, no tag/release). → pinned by Task 1 dry-run (scenario A shape) +
  existing no-release behavior.
- The first rc must compute to exactly `0.1.0-rc.1` (v0.0.0 baseline ancestor + feat
  history) — verify, don't assume. → pinned by Task 1 Step 4 dry-run.
- Promotion (`staging` merged into `master`) must release the FINAL `X.Y.Z`, not
  another rc — documented semantic-release behavior; verified by reasoning in Task 1
  Step 5, end-to-end at the bootstrap cycle (operator-observable).
- rc GitHub Releases must be marked as prerelease; final releases must NOT be. →
  pinned by Task 1 Step 2-3 (`prerelease: auto`) + reviewer gate.
- `push: [master]` must stay gated until the operator enables it — the first final
  release is a deliberate dispatch. → pinned by Task 2 Step 1 (trigger list).
- AGENTS.md must not contradict the new flow anywhere (staging rules, promotion
  prefixes, gotchas). → pinned by Task 3 Step 4 consistency grep.

---

### Task 1: Release config — prerelease branch + prerelease marking

**Files:**
- Modify: `.releaserc.json`
- Modify: `.goreleaser.yaml`

**Interfaces:**
- Consumes: nothing (first task).
- Produces: `.releaserc.json` with the staging prerelease-branch config and
  `.goreleaser.yaml` with `release.prerelease: auto`, consumed by Task 2's workflow
  (which triggers semantic-release on `staging` pushes).

**Note:** goreleaser and semantic-release are not in the repo toolchain. Validate ad
hoc (`npx semantic-release`; `go install github.com/goreleaser/goreleaser/v2@latest`
if `goreleaser check` is needed). Do NOT add them to `mise.toml`/`go.mod`.

- [ ] **Step 1: Modify `.releaserc.json`** — change `"branches": ["master"]` to
  `"branches": ["master", {"name": "staging", "prerelease": "rc"}]`. No other changes:
  plugins stay exactly as they are.

- [ ] **Step 2: Modify `.goreleaser.yaml`** — add `prerelease: auto` under the existing
  `release:` section (which keeps `disable: false`), with a comment: rc tags (semver
  prerelease) are marked as GitHub prereleases automatically; final releases are
  unaffected.

- [ ] **Step 3: Validate the configs** — Run: `goreleaser check` (install ad hoc if
  absent) and confirm `.releaserc.json` parses (`python3 -m json.tool .releaserc.json`
  or equivalent). Expected: no errors.

- [ ] **Step 4: Dry-run the first rc (scenario A)** — in the worktree, simulate the
  bootstrap state with throwaway LOCAL refs only (never push them):
  1. `git tag v0.0.0 <commit>` where `<commit>` is an ancestor of `dev` HEAD (e.g. the
     local `master` HEAD if `git merge-base --is-ancestor master dev` succeeds;
     otherwise the merge-base commit).
  2. `git checkout -b staging` (from the current worktree HEAD, i.e. dev content).
  3. `npx semantic-release --dry-run --no-ci` (add `--debug` as needed).
  Expected: computed next version **0.1.0-rc.1** with release notes generated. If it
  computes anything else, fix the config and re-verify.
  4. Clean up: `git checkout <worktree-branch> && git branch -D staging && git tag -d
  v0.0.0`.
  If semantic-release refuses to run locally, verify the computation by reasoning over
  the commit-analyzer + prerelease-branch semantics and note it in the commit body.

- [ ] **Step 5: Verify promotion semantics (scenario B) by reasoning** — the official
  pre-releases recipe documents that merging the prerelease branch into the release
  branch releases the FINAL version (beta `2.0.0-beta.N` merged into master → `2.0.0`),
  and that the prerelease branch must be re-synced from the release branch before the
  next cycle. Confirm the spec's flow matches the recipe (it does — see spec
  Constraints) and record the conclusion in the commit body. End-to-end verification
  happens at the bootstrap cycle (operator-observable: rc.1 → … → v0.1.0).

- [ ] **Step 6: Commit** — `git add .releaserc.json .goreleaser.yaml` + Conventional
  Commit (e.g. `build(repo): add staging prerelease branch to release config`), body
  noting the dry-run result and the promotion-reasoning conclusion.

---

### Task 2: Release workflow — staging trigger + comment rewrite

**Files:**
- Modify: `.github/workflows/release.yaml`

**Interfaces:**
- Consumes: `.releaserc.json` (Task 1) — semantic-release reads the branches config
  from the checkout and acts on the triggering branch.
- Produces: the updated workflow. The operator's bootstrap uses it: the `staging`
  creation push publishes `rc.1`; every `dev → staging` merge publishes `rc.N`; a
  dispatch on `master` publishes the final.

- [ ] **Step 1: Update `.github/workflows/release.yaml`** —
  - `on:` becomes:
    ```yaml
    on:
      push:
        branches: [staging]
      workflow_dispatch:
    ```
    (`push: [master]` stays OUT — the operator enables it after the first cycle is
    verified, per the existing plan.)
  - Rewrite the header comment for the staging flow: merges into `staging` publish
    `vX.Y.Z-rc.N` GitHub prereleases; `staging → master` promotion + dispatch on master
    publishes the final `X.Y.Z`; `push: [master]` is gated until the operator enables
    it; keep the `v0.0.0` baseline prerequisite note (it must be an ancestor of
    `staging`).
  - Everything else stays: permissions, concurrency (`release-${{ github.ref }}`,
    `cancel-in-progress: false`), checkout `fetch-depth: 0`, Node/Go setup,
    goreleaser install-only, the `npx -p semantic-release -p @semantic-release/exec`
    step and its `GITHUB_TOKEN` env.

- [ ] **Step 2: Validate the workflow** — Run: `actionlint .github/workflows/release.yaml`
  (install actionlint if absent); if unavailable, confirm the YAML parses and review
  carefully. Expected: no errors.

- [ ] **Step 3: Review trigger semantics** — confirm by reading the workflow: a push
  to `staging` (including the branch-creation push) runs semantic-release with the
  checkout on `staging` → prerelease config → `rc.N`; `workflow_dispatch` on `master`
  → final release; the concurrency group stays per-ref. No changes needed beyond
  Step 1 if this holds.

- [ ] **Step 4: Commit** — Conventional Commit (e.g.
  `ci(repo): trigger release workflow on staging pushes for the rc channel`), body
  noting the gated `push: [master]`.

---

### Task 3: AGENTS.md — branch model, flow, commit conventions

**Files:**
- Modify: `AGENTS.md` (Branch & worktree workflow; Commit conventions; Gotchas)

**Interfaces:**
- Consumes: the approved spec (Decision 2 flow, Decision 7 wording guidance).
- Produces: the updated AGENTS.md — the standing rules parallel agents follow.

- [ ] **Step 1: Update "Branch & worktree workflow"** — add `staging` as a third root
  branch: protected (PR-only), history read-only, never committed to directly; the
  release flow becomes worktree → `dev` (unchanged) → PR `dev → staging` (rc cycle —
  cutting an rc is an operator act: the operator opens the PR when dev is ready for
  testing) → PR `staging → master` (promotion; final release) → re-sync PR
  `master → staging` (baseline for the next cycle). The main checkout stays on `dev`.

- [ ] **Step 2: Update "Commit conventions"** — merge prefixes: worktree → `dev`:
  `merge:` (unchanged); `dev → staging`: `merge:`; `staging → master` promotion:
  `release:` (moved from `dev → master`); `master → staging` re-sync: `merge:`.

- [ ] **Step 3: Sweep stale references** — grep AGENTS.md for `dev → master` /
  `dev -> master` and any promotion wording that no longer matches (e.g. Gotchas);
  update to the staging flow. Also mention the rc channel where the release flow is
  described, if a natural spot exists.

- [ ] **Step 4: Consistency check** — re-read the updated sections against the spec
  (Decisions 2, 6, 7); no contradictions, no leftover `dev → master` promotion text.

- [ ] **Step 5: Commit** — Conventional Commit (e.g.
  `docs(repo): document staging branch and rc release flow`).

---

## Operational follow-up (not a code task)

After this lands on `dev` (merged + pushed), the operator runs the bootstrap (spec
Decision 8):

1. Verify the `v0.0.0` baseline prerequisite: push the `v0.0.0` tag to `origin/master`
   (`git tag v0.0.0 <master-head-sha> && git push origin v0.0.0`), after confirming it
   is an ancestor of `dev` (`git merge-base --is-ancestor origin/master dev`; if
   `master` moved, merge `master → dev` first).
2. Create `staging` from `dev` and push it — the creation push triggers the release
   workflow → **`v0.1.0-rc.1`** (feat commits since v0.0.0 → minor). Then set branch
   protection on `staging` (PR-only) in GitHub repo settings.
3. rc cycle: fixes land on `dev` → operator opens PR `dev → staging` → `rc.2`, …
   Users install by pinning the exact version (`version = "0.1.0-rc.1"` in
   `required_providers`).
4. Promotion: operator opens PR `staging → master` (the PR's CI run is the
   end-to-end test); then dispatches `release.yaml` on `master` → final **`v0.1.0`**
   (`push: [master]` still gated).
5. Re-sync: PR `master → staging` (mechanical).
6. Enable the `push: [master]` trigger in `release.yaml` for ongoing automatic final
   releases.

This supersedes the operational follow-up in
`docs/superpowers/plans/2026-12-11-release-versioning.md` (promotion → seed → dispatch
v0.1.0 directly): the first promotion is now `staging → master`, and v0.1.0 is cut
through the rc channel.
