# Release & Versioning — Design

**Date:** 2026-12-11
**Status:** Approved by operator in conversation ("Ok. Siga as recomendacoes") —
deliberate first release, initial version v0.1.0
**Scope:** establish semantic versioning + automated releases for the provider as a
prerequisite for the `dev → master` promotion. Adds a release workflow,
`.goreleaser.yaml`, and `.releaserc`; wires semantic-release (version determination)
to GoReleaser (build + release). Does NOT publish to the OpenTofu registry.

## Intent

The provider has no release mechanism today: `VERSION := 0.1.0` is hardcoded in the
Makefile, there are no git tags, and there is no release automation. Before promoting
`dev → master` (branch-protected, PR-only), we need a trustworthy way to (1) determine
the provider version from the conventional-commit history and (2) publish versioned,
multi-platform release artifacts. This design adds that mechanism.

## Goals

- Version is derived from conventional commits with semantic-release semantics:
  `fix` → patch, `feat` → minor, `BREAKING CHANGE`/`!` → major
  (e.g. v1.0.0 →fix→ v1.0.1 →feat→ v1.1.0 →break→ v2.0.0).
- Each release produces a GitHub Release whose notes carry the changelog, plus
  multi-platform `terraform-provider-lima` binaries and checksums.
- The mechanism respects the `master` branch protection (PR-only): no direct commits
  to `master`.
- It aligns with the existing AGENTS.md commit conventions (which already mirror
  semantic-release) and the Makefile's registry intent.

## Non-goals

- Publishing to the OpenTofu/HashiCorp registry (`registry.opentofu.org/motim/lima`) —
  a separate follow-up (needs signed manifests + registry registration).
- Homebrew tap or other distribution channels.
- Changing provider code or the existing CI test/lint/security workflows (except the
  stale "dormant" comments — see Decisions).
- Pre-release/RC pipelines (addable later via semantic-release prerelease branches).

## Constraints

- `master` is branch-protected: direct pushes (including a changelog commit) are
  blocked; only PRs merge. Tag pushes and GitHub Release creation are NOT blocked
  (protection covers branch refs, not tags).
- The repo is brand-new on GitHub; the existing workflows are not yet registered
  (first-push indexing lag). The promotion PR is the end-to-end CI test. A new
  release workflow only activates once it lands on `master`.
- GoReleaser's versioning is tag-based; it cannot derive a version from commit types
  alone — hence semantic-release as the version brain.
- The Go toolchain pin is being bumped to 1.27.5 in a parallel activity (govulncheck);
  the release workflow must use the go.mod-pinned Go.

## Approaches considered

- **semantic-release + GoReleaser (chosen).** semantic-release's
  `@semantic-release/commit-analyzer` (angular preset) parses conventional commits and
  computes the next version; `@semantic-release/exec` then invokes `goreleaser release`
  to build and publish. This is GoReleaser's official cookbook pattern. Trade-off:
  introduces a Node step in the release workflow (contained — dev stays Go).
- **semantic-release alone.** Would determine the version + tag + GitHub Release, but
  multi-platform binary building would need hand-rolled wiring (goos/goarch matrix,
  archives, checksums). More manual, less standard for a Go provider.
- **GoReleaser alone.** Cannot compute the version from commit types (tag-based
  versioning) — fails the core requirement.
- **Hand-rolled script** (parse commits, bump, tag, build). Zero deps but reinvents
  breaking-change/revert edge cases — too risky for this repo's rigor.

## Decisions

1. **Tooling: semantic-release (version) + GoReleaser (build/release).** Rationale
   above; the combination is the GoReleaser-officially-documented path.
2. **Version semantics: angular preset + `@semantic-release/commit-analyzer`.** Matches
   AGENTS.md conventions exactly (fix/feat/BREAKING CHANGE). No custom releaseRules
   initially.
3. **Release ownership + branch-protection handling.** GoReleaser owns the GitHub
   Release (it creates the release and uploads archives + checksums); semantic-release
   owns version determination, the git tag, and the release notes. Concretely: omit BOTH
   `@semantic-release/git` (would commit a changelog to `master` — blocked by protection)
   and `@semantic-release/github` (GoReleaser already owns the release; this is the common
   cookbook pattern — the cookbook uses `@semantic-release/exec`, not the github plugin).
   semantic-release's core creates + pushes the tag (tag pushes are not blocked by
   protection), and `@semantic-release/exec` passes the generated notes to
   `goreleaser release --release-notes`. The changelog lives in the release notes, NOT as
   a commit on `master` — matching AGENTS.md's "changelog in the body to feed release
   notes". ⚠️ Builder must verify tag creation + push works without the git plugin on the
   chosen semantic-release version; if it does not, fall back to a release bot with a
   protection bypass and flag it to the operator.
4. **Release workflow: `.github/workflows/release.yaml` — first release is deliberate
   (operator decision).** The workflow ships with `workflow_dispatch` ONLY, so the
   promotion merge does NOT auto-release. After the promotion + CI verification, the
   operator manually triggers the first release (v0.1.0); once satisfied, the
   `push: branches: [master]` trigger is enabled for ongoing automatic releases.
   semantic-release releases only when there are releasable commits (otherwise exits
   cleanly, no tag/release). Permissions: `contents: write` (tag + release). Sets up Node
   (semantic-release) and Go (go.mod-pinned, goreleaser). `fetch-depth: 0` so the full
   history is analyzed.
5. **Build artifacts: GoReleaser `builds` for `terraform-provider-lima`** across
   `linux/{amd64,arm64}`, `darwin/{amd64,arm64}`, `windows/amd64`, with `archives` +
   `checksum`; GoReleaser also creates the GitHub Release and uploads these assets.
   Version injected via `ldflags: -X main.version={{.Version}}`. Archive naming kept
   registry-friendly for the future registry work.
6. **Initial version: v0.1.0 (operator-confirmed).** No tags exist. The first released
   version is **v0.1.0** (matches the Makefile; signals pre-1.0). The seeding mechanism
   (initial tag vs semantic-release first-release configuration) is left to the builder
   and must be verified.
7. **Makefile `VERSION`:** keep as the local-dev default but derive from the nearest git
   tag when available (e.g. `VERSION ?= $(shell git describe --tags --abbrev=0
   2>/dev/null || echo 0.1.0)`), so local builds track the released version. Release
   builds use goreleaser's ldflags, not the Makefile.
8. **Stale workflow comments:** update the "dormant until published" notes in
   `security.yaml`/`compat.yaml` (the repo is now live). Small cleanup, included in this
   activity.
9. **`release:`/`merge:` commit types are invisible to versioning (intended).** AGENTS.md's
   `release:` (dev→master promotion) and `merge:` (worktree merge) prefixes are workflow
   mechanics, not semantic-version signals — the angular preset ignores them, so they never
   bump on their own and NO releaseRules should be added for them. A promotion still
   triggers a release via the feat/fix/BREAKING commits it carries; a docs/chore-only
   promotion produces no release. This is intended — do not "fix" it.

## Resolved (operator)

- **First-release gating → deliberate.** The promotion must NOT auto-release; the first
  release (v0.1.0) is a manual act. Folded into Decision 4.
- **Initial version → v0.1.0.** Folded into Decision 6.

## Left to the builder

- Exact `.releaserc` plugin list + semantic-release version; verify tag + release
  creation without `@semantic-release/git`.
- `.goreleaser.yaml` (builds/archives/checksums/ldflags; whether to use registry-friendly
  archive naming).
- The release workflow's Node/Go setup steps + concurrency/permissions.
- The initial-version seeding mechanism (given the operator's answer).
- Makefile `VERSION` derivation (exact expression; keep `make build`/`make install`
  working).
- Whether to add a `make release-dry-run` or a CI check for the release config.
