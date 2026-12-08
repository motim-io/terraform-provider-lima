# Design: RestartAfterEditError — power-state truthfulness in the edit orchestration

Date: 2026-12-08
Status: approved (approach B, operator: "Sim")
Roadmap: Next → first item ("`RestartAfterEditError`")

## Intent

The instance Update orchestrates in-place edits as **stop → edit → restore
power state**. Two failure points after the VM was stopped for the edit leave
the world inconsistent with state:

1. **`EditInstance` fails** (config NOT applied): the VM stays stopped while
   the prior state still claims `running=true`. Workloads stay down until the
   next apply, and state is untruthful in the meantime.
2. **`restoreRunning` fails** (config WAS applied, restart failed): a generic
   "Unable to Update Instance Power State" error, prior state preserved —
   untruthful on two axes (`running=true` with a stopped VM, and stale config
   values while the new config is already applied). The next apply re-edits
   (redundant work) before converging.

This feature makes the orchestration keep state truthful and the VM in its
original power state as far as best-effort allows.

## Goals

- Restore-failure (point 2): dedicated diagnostic ("Instance Updated but
  Restart Failed") + truthful state recorded despite the error: plan model
  (the config WAS applied) + `running=false` + best-effort refresh. The next
  apply converges without re-editing (config equal; `running` diff retries the
  start via `applyRunning`).
- Edit-failure after stop (point 1): best-effort restore of the ORIGINAL power
  state (start when the pre-fetch showed the VM running); the edit error's
  detail says whether power was restored. Prior state is preserved (config was
  not applied — writing plan values would be untruthful).
- Degraded-start tolerance applies to both restores (warning, not error).
- 100% unit coverage on new code; no schema changes (no docs regen).

## Non-goals

- Domain sentinel (`ErrRestartAfterEditError`): the stop/edit/restore flow is
  entirely resource-local — no cross-package `errors.Is` consumer exists, so a
  sentinel would be dead code. "Dedicated error" = dedicated diagnostic
  summary/detail. (Approach C, rejected.)
- `applyRunning` (power-only) failures: prior state is already truthful there
  (start failure → VM stopped, prior state said stopped; stop failure → VM
  running, prior state said running). No change.
- `stopForEdit` failures: no side effect happened yet; prior state truthful.
- Automatic retry within the same apply beyond the best-effort power restore.
- Disk/network resources (no edit orchestration there).

## Constraints

- Provider imports only `internal/domain`; no new domain types needed.
- Truthful state: `running=false` on restore failure (the degraded case —
  start failed but VM running — keeps the existing warning path). When the
  best-effort refresh fails the plan values remain, accepted as in
  partial-create recovery ("an unreadable instance is almost certainly gone";
  the next Read corrects).
- No `//nolint:`; `make lint` green; backward compatible (no state upgrade).

## Approaches considered

1. **Strict ROADMAP (point 2 only).** Dedicated error + truthful state on
   restore failure; point 1 untouched. Rejected: point 1 leaves the VM
   unexpectedly stopped with untruthful state until the next apply — the same
   orchestration, small delta to fix.
2. **Full power-state truthfulness (chosen).** Point 2 as in approach 1, plus
   point 1 best-effort power restore. Operator approved ("Sim").
3. **Domain sentinel.** Dead code (resource-local flow). Rejected.

## Design

### Point 2 — restore failure recovery (`applyEdit`)

When `restoreRunning` returns a hard error after a successful `EditInstance`:

- `recoverAfterFailedRestore(ctx, svc, plan, state, name, cause, resp)`:
  - copy `state.ID` into the plan model (known; the refresh would set the
    same value when it succeeds),
  - force `running=false`,
  - best-effort `refreshInstance` (live values win when readable),
  - `resp.State.Set(ctx, &plan)` — framework v1.19.0 persists state set
    alongside an error diagnostic (`server_updateresource.go` assigns
    `resp.NewState = &updateResp.State` unconditionally; the null-state check
    only fires when there are NO error diagnostics),
  - `AddError("Instance Updated but Restart Failed", ...)` naming: the config
    was applied, the restart failed, the instance is recorded stopped in
    state, the next apply retries the start, and `tofu destroy` works.

### Point 1 — edit-failure power restore (`applyEdit`)

When `EditInstance` returns an error and the pre-fetch `inst.Status` was
Running (the VM was stopped for the edit):

- best-effort `startInstanceWithTolerance`: success → the edit error detail
  gains "power state was restored"; degraded → the existing degraded-start
  warning; hard error → the detail gains that power could NOT be restored
  (instance stopped).
- When `inst.Status` was not Running: no restore attempt (nothing to undo);
  detail unchanged.
- Prior state is preserved in both cases (no state write — the config was not
  applied).

### Convergence

- Point 2: next apply — config attributes equal (state now holds the applied
  values), `running` plan=true vs state=false → `applyRunning` starts the VM.
  No re-edit.
- Point 1: VM back in its original power state; prior state truthful; no diff
  on the next apply.

## Left to the builder

- Exact diagnostic wording (must name: config applied / restart failed, the
  recorded-stopped fact, next-apply retry, destroy remedy; for point 1:
  whether power was restored).
- Whether recovery lives in `resource_instance.go` or a helper file.
- Test structure/names (fake instance service; cover: restore-failure state
  write + convergence via a second Update, restore-failure with refresh
  failure, edit-failure restore success/degraded/error, edit-failure with a
  stopped VM, prior-state preservation).