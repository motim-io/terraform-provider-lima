# Release Candidate Flow (staging branch) — Design

**Date:** 2026-12-11
**Status:** Approved by operator in conversation ("Aprovado", 2026-12-11) — includes
Decision 8 (first release goes through the rc channel) and the `rc` identifier
**Scope:** add a public beta/rc release channel: a protected `staging` branch publishes
`vX.Y.Z-rc.N` GitHub prereleases via semantic-release's prerelease-branch mechanism;
promotion `staging → master` cuts the final release. Follow-up to
`2026-12-11-release-versioning-design.md` (which anticipated "Pre-release/RC pipelines
(addable later via semantic-release prerelease branches)"). Does NOT publish to the
OpenTofu registry and does not change provider code or the CI test/lint workflows.

## Intent

The provider needs a public prerelease channel: people willing to accept the risk of an
unstable version can install and test it before the final release. The mechanism is
semantic-release's prerelease-branch model on a dedicated `staging` branch (operator's
choice: approach C, branch named `staging`). Every merge into `staging` publishes
`X.Y.Z-rc.N` as a GitHub prerelease; merging `staging → master` promotes the pending
version to the final `X.Y.Z`.

## Goals

- Public rc channel: every merge into `staging` carrying releasable commits publishes
  `vX.Y.Z-rc.N` — a GitHub Release marked as prerelease, with the same multi-platform
  archives + checksums as final releases.
- Opt-in installation: users pin the exact prerelease version
  (`version = "0.1.0-rc.1"` in `required_providers`); stable constraints (`~>`, `>=`)
  never select prereleases (Terraform/OpenTofu CLI behavior, by design).
- Promotion: a `staging → master` PR publishes the final `X.Y.Z` (semantic-release
  promotes the prerelease base — documented behavior).
- Branch protection respected: `staging` and `master` are PR-only; `dev` remains the sole
  integration branch and the worktree workflow is unchanged.
- The first release (v0.1.0) goes through the full rc channel, validating the whole
  pipeline — including the public channel — before the final is cut (operator may
  override; see Decision 8).

## Non-goals

- Publishing to the OpenTofu/HashiCorp registry (separate follow-up per the
  release-versioning spec; once the provider lands there, exact rc pinning is the
  delivery mechanism — whether registry.opentofu.org indexes GitHub prereleases is to
  be verified then).
- Homebrew tap or other distribution channels.
- `beta`/`alpha` channels — one prerelease channel only (`rc` on `staging`).
- Changes to provider code or the CI test/lint/security/compat workflows.

## Constraints

- semantic-release prerelease-branch semantics (verified against the official docs,
  2026-12-11):
  - `{name: "staging", prerelease: "rc"}` → each push carrying releasable commits
    publishes `X.Y.Z-rc.N`: the base version stays fixed while the identifier
    increments (`0.1.0-rc.1`, `-rc.2`, …); a `BREAKING CHANGE` bumps the base.
  - Merging `staging` into `master` releases the final version (official pre-releases
    recipe: beta `2.0.0-beta.N` merged into master → `2.0.0` released on the default
    channel).
  - A branch definition whose branch does not exist yet is ignored → the config can
    ship before the `staging` branch is created.
  - After promotion, the prerelease branch must be re-synced with the release branch
    before the next cycle (recipe: "first update the beta branch with all the changes
    from master"); otherwise the next cycle computes versions from a stale base.
- GoReleaser `release.prerelease: auto` marks the GitHub Release as prerelease when the
  tag carries a prerelease indicator (docs example: `v1.0.0-rc1`; semantic-release's
  `rc.N` form is a valid semver prerelease — builder verifies detection).
- Terraform/OpenTofu CLI selects prerelease versions only via exact version
  constraints — the channel's delivery mechanism is `version = "X.Y.Z-rc.N"` pins.
- The `v0.0.0` baseline tag (existing plan's prerequisite) must be an ancestor of
  `staging` so the first rc computes `0.1.0-rc.1` (not `1.0.0-rc.1`).
- Root branches are shared with parallel agents: `staging` becomes a third root branch —
  protected, PR-only, never committed to directly, history read-only.
- Push triggers fire from the workflow file present on the pushed branch (standard
  GitHub Actions behavior); `workflow_dispatch` remains the safety net.

## Approaches considered

- **A. Manual dispatch gate from `master`.** The operator dispatches an rc workflow
  from master between promotion and the final release. Fits the operator-driven culture
  but keeps every rc cut manual and cuts rcs from a branch that is not the release
  source. Rejected by the operator in favor of C.
- **B. Continuous channel from `dev`.** Mark `dev` as the prerelease branch: every
  merge into dev publishes an rc. A true continuous channel with zero manual steps —
  but merges into dev carry no CI (CI runs on PRs and master pushes), so a public
  channel would publish untested code; rc churn on every activity merge; changes
  dev's meaning. Rejected.
- **C. Dedicated prerelease branch (chosen — named `staging`).** semantic-release's
  standard prerelease model: `dev → staging → master`. Every merge into staging
  publishes an rc automatically; promotion is a PR; the official recipe documents the
  promotion and re-sync semantics. Costs: a third root branch and two PR hops per
  release cycle. The operator chose C and named the branch `staging`.

## Decisions

1. **Branch + identifier.** `.releaserc.json`:
   `"branches": ["master", {"name": "staging", "prerelease": "rc"}]`.
   Tags `v0.1.0-rc.1`, `v0.1.0-rc.2`, …; final `v0.1.0`. The identifier is `rc`, not
   the branch name (`prerelease: true` would yield `0.1.0-staging.1`). semantic-release's
   native dot form (`rc.N`) is kept — valid semver, valid for exact pinning; no custom
   tagFormat.
2. **Flow.** worktree → `dev` (unchanged) → PR `dev → staging` (rc cycle) → testing →
   PR `staging → master` (promotion; final `X.Y.Z`) → re-sync PR `master → staging`
   (baseline for the next cycle). Cutting an rc is an operator act: the operator opens
   the `dev → staging` PR when the current dev state is ready for testing.
3. **`staging` is protected (PR-only)** like `master`: semantic-release's docs recommend
   protecting release branches (anyone who can push can publish a release); the PR hops
   give every rc a CI gate (lint + unit + examples).
4. **Release workflow.** `release.yaml` gains `push: branches: [staging]` (automatic rc
   on every merge into staging) and keeps `workflow_dispatch` (safety net + first-cycle
   control). `push: [master]` stays gated per the existing plan — the operator enables
   it after the first cycle is verified. semantic-release acts on the triggering branch;
   one workflow serves rc and final releases. The header comment is rewritten for the
   staging flow.
5. **GoReleaser.** `release.prerelease: auto` in `.goreleaser.yaml` — rc tags are marked
   as GitHub prereleases automatically; final releases are unaffected.
6. **Re-sync step.** After each `staging → master` promotion, merge `master → staging`
   (PR, mechanical) so the next rc cycle computes from the released baseline. Without
   it, semantic-release on staging sees the stale prerelease tag as the last release and
   the next cycle's base version is wrong (official recipe pattern).
7. **AGENTS.md updates.** `staging` as a third root branch (protected, PR-only, history
   read-only); the promotion flow `dev → staging → master` plus re-sync; commit
   conventions for the new merges (`merge:` for `dev → staging` and the re-sync;
   `release:` stays with the promotion merge — now `staging → master`). Exact wording
   left to the builder.
8. **Bootstrap: the first release goes through the rc channel** (operator may override).
   Sequence:
   1. This design + the implementation land on `dev` (workflow + config changes).
   2. Operator pushes the `v0.0.0` baseline tag to `origin/master` (existing
      prerequisite; verify it is an ancestor of `dev` — if `master` moved, merge
      `master → dev` first).
   3. Operator creates `staging` from `dev` (carries the updated workflow) and protects
      it (PR-only).
   4. Creating/pushing `staging` triggers the release workflow → `v0.1.0-rc.1` (feat
      commits since v0.0.0 → minor). Users can pin `0.1.0-rc.1`.
   5. Fixes land on `dev` → PR `dev → staging` → `rc.2`, …
   6. PR `staging → master` (promotion; the PR's CI run is the end-to-end test); the
      operator dispatches `release.yaml` on master → final `v0.1.0` (push:[master]
      still gated).
   7. Re-sync `master → staging`; enable `push: [master]` for ongoing cycles.

   Rationale: validates the whole pipeline — including the public channel — before the
   deliberate first final release, matching the repo's deliberate-release culture.
   Alternative (operator override): keep the original plan (promotion → seed tag →
   dispatch v0.1.0 directly) and start the rc channel with the next version.

## Resolved (operator)

- Purpose: a public beta/rc channel — people willing to accept the risk can use
  unstable versions.
- Approach C, with the branch named `staging`.

## Left to the builder

- Exact workflow trigger wiring and branch detection under `actions/checkout`
  (semantic-release's CI environment on push events); verify with `--dry-run` locally.
- Dry-run validation of the full cycle: rc computation on staging, promotion on master,
  re-sync, next-cycle base version (`npx semantic-release --dry-run` +
  `goreleaser build --snapshot`).
- GitHub branch-protection setup for `staging` (operator action; document it).
- AGENTS.md wording for the new branch rules and merge prefixes.
- Whether the first `staging` push (branch creation) or an explicit merge cuts `rc.1`
  (both trigger the workflow; pick one and document it).
