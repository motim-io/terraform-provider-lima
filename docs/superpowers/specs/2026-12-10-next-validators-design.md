# Next validators: name shape + cross-attribute suite

Design for the two remaining ROADMAP **Next** items. Approved by the operator
2026-12-10 (including the 76-char decision below).

## Intent and why

The ROADMAP Next lists two items still open after the 2026-12-10 audit:

1. **Plan-time name shape validator** — catch invalid instance names at
   `terraform validate` / plan time instead of at apply.
2. **Cross-attribute validation suite** — catch configurations the schema
   cannot express (conflicting or ignored attributes) before Lima runs.

Both improve developer experience: a misconfiguration surfaces during
`terraform validate`/`plan` with an actionable message, not mid-apply after a
VM has been created.

## Goals

- Validate the instance **name shape** against Lima's own rules at plan time.
- Add the four **cross-attribute checks** the ROADMAP names:
  - duplicate mount locations
  - duplicate port forwards
  - plain-mode warnings (`plain = true` alongside mounts/port-forwards)
  - socket-path budget vs `LIMA_HOME`

## Non-goals

- **Not replacing** the existing apply-time socket-path guard
  (`validateSocketPath` in `internal/lima`, used by create/clone). The plan-time
  check complements it, it does not remove it.
- Not implementing any ROADMAP **Later** item.
- Not changing `name_prefix` behaviour — the prefix is still applied by the
  provider; the shape check runs on the logical name, and the combined real
  name is only relevant to the length/socket-path budget.
- Not validating remote-host name shape differently — the shape rules are
  host-independent.

## Constraints

- **Mirror Lima, do not invent.** The name rules come from Lima's
  `pkg/identifiers` + `pkg/limatype/dirnames` (see below); the provider must not
  be stricter or looser than Lima, or it will reject names Lima accepts (or let
  through names Lima rejects).
- **Reuse existing infrastructure.** `ValidateConfig` already hosts the
  networks-exclusivity, port-range, and autostart-user checks; the list identity
  helpers (`mountIdentity`, `portForwardIdentity` in `listedit.go`) already
  encode Lima's notion of entry identity.
- **Warnings never fail the plan.** Best-effort, like the existing
  autostart-user and host-capability warnings.
- Repo guardrails: no `nolint`, 100% unit coverage, worktree workflow,
  Conventional Commits.

## The name rules (from Lima, authoritative)

`limatype/dirnames.ValidateInstName` = `identifiers.Validate` **and** no
`.yml`/`.yaml` suffix. `identifiers.Validate`:

- regex `^[A-Za-z0-9]+([._-][A-Za-z0-9]+)*$` — alphanumeric runs joined by
  single `.`, `_`, or `-` separators (no leading/trailing/adjacent separators).
- **max length 76** (`maxLength` in `identifiers/validate.go`).
- non-empty.
- plus `ValidateInstName` rejects a trailing `.yml`/`.yaml` (case-insensitive).

Separately, Lima's create/clone enforce a **socket-path budget**: the instance
dir + SSH socket path under `LIMA_HOME` must stay under `UNIX_PATH_MAX` (104 on
macOS). This is a path-length concern, distinct from the 76-char name limit.

## Approaches considered

- **A — `ValidateConfig` for the shape + duplicate/plain checks; `ModifyPlan`
  for the socket-path budget.** Chosen. `ValidateConfig` is what
  `terraform validate` runs and already hosts config-level cross-attribute
  checks; it needs no host or Lima invocation. The socket-path budget depends on
  the resolved `LIMA_HOME` (provider/client), which `ModifyPlan` has.
- **B — everything in `ModifyPlan`.** Rejected: `ModifyPlan` runs at `plan`, not
  `terraform validate`, so name-shape and duplicate errors would not surface at
  validate time — the ROADMAP explicitly wants "catch these at `terraform
  validate` without running Lima".
- **C — defer to apply-time (let Lima reject).** Rejected: defeats the purpose
  (early, actionable feedback) and the ROADMAP item.

## Design decisions (approved)

1. **Name length limit is 76, not 63.** The ROADMAP's "63-char limit" was a
   RFC-1123 DNS-label figure that does not match Lima; the operator approved
   mirroring Lima's `identifiers.Validate` `maxLength = 76`.
2. **Name shape validator** — in `ValidateConfig`: regex + max 76 + no
   `.yml`/`.yaml` on the logical `name`. **Error** (a hard Lima constraint).
   Unknown/null names skip (cannot be validated yet).
3. **Duplicate mount locations** — in `ValidateConfig`, reusing `mountIdentity`:
   two `mounts` entries with the same normalized location. **Error**.
4. **Duplicate port forwards** — in `ValidateConfig`, reusing
   `portForwardIdentity`: two `port_forwards` entries with the same identity.
   **Error**.
5. **Plain-mode warning** — in `ValidateConfig`: when `plain = true` and
   `mounts` and/or `port_forwards` are set, **warn** that Lima ignores them in
   plain mode (it does not fail). Mirrors Lima's own "plain mode … will be
   ignored" behaviour.
6. **Socket-path budget vs `LIMA_HOME`** — **error**, computed at plan time from
   the real name (prefix + logical) and the host's `LIMA_HOME`, complementing the
   apply-time guard. Reuses Lima's socket-path formula/suffix so it cannot drift.

## What's left to the builder / plan

- Exact placement of the socket-path budget check and how to reuse Lima's
  socket-path formula without importing `internal/lima` (the provider depends on
  `domain` interfaces only) — likely a small shared helper or a domain-exposed
  constant/formula; the plan settles this.
- Whether the name-shape check also runs in `ModifyPlan` to cover the combined
  real-name length (prefix + logical) — the plan decides, keeping `ValidateConfig`
  as the validate-time entry point.
- Diagnostic summaries/details wording and the test matrix (each check: pass,
  fail, skip-on-unknown).