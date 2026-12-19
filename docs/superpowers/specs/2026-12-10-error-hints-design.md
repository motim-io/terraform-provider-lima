# Design: Dedicated error hints for common failure modes

Date: 2026-12-10
Status: proposed
Roadmap: Later → Service parity — developer experience

## Intent

The provider surfaces `limactl` failures as `CommandError` with sanitized
stderr, and domain sentinels for `errors.Is` matching. Users hitting common
failures — deleting a disk attached to a VM, creating a resource that already
exists on the host — get the raw `limactl` message with no guidance. This
item adds dedicated hints: errors that name the cause and suggest the next
step.

Three hint families (ROADMAP):

1. Disk-in-use errors naming the holding instance.
2. Already-exists errors suggesting import.
3. Per-operation troubleshooting hints.

## Goals

- Disk delete while attached: the diagnostic names the instance(s) holding
  the disk and what to do (detach first).
- Create collision (instance/disk/network already on the host but not in
  state): the diagnostic suggests `terraform import`.
- Per-operation hints: a small curated set of troubleshooting hints keyed by
  operation + failure reason, rendered in the diagnostic detail.
- No behavior change: hints attach to diagnostics; `errors.Is` sentinel
  matching unchanged; the apply still fails.

## Non-goals

- Changing sentinel semantics or `limactl` invocations.
- Rewriting every error message (only the three families above).
- Remote-host transport errors (they already render dedicated diagnostics).

## Constraints

- The provider (`internal/provider`) renders diagnostics; the lima package
  owns `limactl` error classification (`isErrorReason`,
  `HasCommandErrorReasonFunc`).
- The holding-instance lookup is best-effort: if it fails, the hint degrades
  to the plain error — the delete flow is never blocked by hint machinery.
- 100% unit coverage on new code via fake domain services.

## Approaches considered

- **A — enrich in the provider layer (recommended):** the resource knows the
  state/config context (which disk, which instances exist); query attachments
  best-effort and append hint text to the diagnostic detail.
- **B — enrich in the lima layer:** closer to the `limactl` error, but
  naming holders for a disk-delete error is a cross-resource concern and the
  provider already owns diagnostic rendering.
- **C — static hint table only (no dynamic holder lookup):** cheapest, but
  misses the ROADMAP's "naming the holding instance".

## Design

- **Disk-in-use:** on a delete failure classified as in-use, the resource
  enumerates instances referencing the disk (attachment data already exposed
  by the list services) and appends "held by instance(s): X, Y — detach
  first". Best-effort.
- **Already-exists:** on a create collision (`ErrDiskExists` and the
  instance/network equivalents), append "resource exists on the host but is
  not managed in state — import it: `terraform import lima_disk <name>`".
- **Per-operation hints:** a curated map operation → reason → hint (e.g.
  start on a broken instance, stop on a stopped VM, shrink refusal), appended
  to the diagnostic detail.
- Exact `limactl` error strings pinned from `external/lima-source` during
  planning.

## Left to the builder

- Exact `limactl` stderr strings for each failure reason (verify against
  `external/lima-source`).
- Hint wording (English, user-facing).
- The curated list of operations getting static hints (keep small).