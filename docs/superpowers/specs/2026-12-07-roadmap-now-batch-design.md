# Roadmap Now Batch — Design

**Date:** 2026-12-07
**Status:** Approved by operator in conversation ("Ok. Pode seguir")
**Scope:** the five **Now** items of `ROADMAP.md` (reprioritized 2026-12-07):
environment-driven provider config, examples validation in CI, degraded-start
tolerance, disk grow-only, and dedicated `ErrSSHTransport` diagnostics.

## Intent

Close the five low-effort / medium-to-high-value **Now** items in one batch,
moving each to **Done** in the ROADMAP as it lands. All five are small and
independent; batching keeps overhead proportional (one design doc, one plan,
sequential TDD tasks on `master`, same workflow as the multi-host feature).

## Goals

- Each item lands green: `make lint` + `make test_unit` per task;
  `make test_acc` as the final regression gate; ROADMAP updated per item.
- Respect the architecture rules in `AGENTS.md`: provider depends only on
  `domain`; all Lima interaction via Controller→Service; no `//nolint:`.

## Non-goals

- Any Next/Later roadmap item.
- Per-host (remote) environment configuration — provider-level only.
- Changing example contents (validation only).

## Constraints

- `internal/provider` must not import `internal/lima` (composition-root
  rule; verified: zero production imports today) — motivates moving the SSH
  sentinels to `domain`.
- CI runs on ubuntu; examples validation must not require Lima installed
  (`validate` is schema-only).
- `LIMA_HOME` applies to the **local** host default only; remote hosts keep
  their remote-side `~/.lima` default (local env vars must not leak into
  remote resolution).

## Approaches considered

- **One batch (chosen)** vs one design/plan per item: the items are tiny;
  five full cycles would cost more than the work. Sequential tasks in one
  plan preserve per-item commits and ROADMAP moves.
- Per-item alternatives are recorded as decisions below.

## Decisions (operator-approved)

1. **Environment-driven provider config** — prefix `TF_LIMA_*` (operator's
   suggestion): `TF_LIMA_LIMACTL_PATH`, `TF_LIMA_SSH_PATH`,
   `TF_LIMA_TIMEOUT_SECONDS`, `TF_LIMA_START_TIMEOUT_SECONDS`. Home keeps
   Lima's own `LIMA_HOME` (no TF_ variant). Precedence: provider attribute >
   env > default. The `hosts` map has no env support. Invalid env values fail
   Configure with a clear diagnostic; empty-string env counts as unset.
   Behavior change (intended): users with `LIMA_HOME` set stop having their
   resources silently placed under `~/.lima`.
2. **Examples validation in CI** — new job in `.github/workflows/ci.yaml`
   (ubuntu): install tofu, `make build` + `make install`, then per example
   dir `tofu fmt -check`, `tofu init -backend=false`, `tofu validate`. tofu
   only (repo convention; a terraform compat matrix is a Later item).
3. **Degraded-start tolerance** — when a start call fails, re-inspect the
   instance; if its status is Running, emit `AddWarning` and continue;
   otherwise fail as today. Covers all three start paths (create
   `startIfRunning`, update `applyRunning`, post-edit `restoreRunning`).
   Follows the existing warning precedent (lifecycle_command failures,
   snapshot backend warning).
4. **Disk grow-only** — plan modifier on `lima_disk.size` and
   `lima_instance.disk` (the reference applies it to both). New < old →
   attribute error naming both sizes and the destroy-and-recreate remedy.
   Unknown state/config values skip the check. CLI-side refusal stays as
   backstop.
5. **Dedicated `ErrSSHTransport` diagnostics** — move `ErrSSHTransport` and
   `ErrRemoteLimactlNotFound` to `domain/errors.go` (internal/lima keeps
   aliases for its own API/tests). Provider gets a central helper mapping
   errors to diagnostics: `errors.Is(err, domain.ErrSSHTransport)` → summary
   "SSH Transport Error" + remedy hint (check SSH config/connectivity);
   applied at the service-error diagnostic sites (shared Read/Delete helpers
   + create/update paths).

## Left to the builder

- Exact helper names, file placement, and diagnostic wording (linter-clean,
  ≤120 cols).
- The full list of create/update `AddError` sites receiving the SSH
  classification (all service-error sites; mechanical).
- Env parsing details (int64 parse errors; `hosts` untouched).
- The CI job's tofu installation method (curl script vs package).