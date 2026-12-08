# RestartAfterEditError — power-state truthfulness — implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the instance edit orchestration (stop → edit → restore power) keep state truthful and the VM in its original power state as far as best-effort allows: a failed post-edit restart records truthful state with a dedicated error; a failed edit restores the original power state.

**Architecture:** Resource-local changes only (no domain sentinel — the flow never crosses packages). Point 2 (restore failure) reuses the partial-create recovery mechanism: plan model + `running=false` + best-effort refresh + `resp.State.Set` + dedicated diagnostic. Point 1 (edit failure after stop) best-effort restarts via the existing `startInstanceWithTolerance` and extends the edit error's detail.

**Tech Stack:** Go, terraform-plugin-framework v1.19.0, existing provider fakes.

**Spec:** `docs/superpowers/specs/2026-12-08-restart-after-edit-design.md` (commit `d6dda00`, operator: "Sim" on approach B)

## Global Constraints

- Provider imports only `internal/domain` (never `internal/lima`); no new domain types.
- No `//nolint:`; `.golangci.yaml` untouched; `make lint` green (cyclop ≤10, funlen ≤60, err113, exhaustruct on every struct literal, wsl_v5, lll 120, goconst 3+, noinlineerr).
- 100% unit coverage on new code; every new branch needs a test.
- No schema changes → `make docs-check` must stay clean without regen.
- Conventional commits, one per task; ROADMAP Next → Done in the final task.
- Work on `master` (established workflow for this thread).

## Review Focus

Input classes the spec implies but no single task test names outright — each is pinned to the task that owns the code:

1. **SSH transport failure during the post-edit restore** (remote host): recovery must still record state; the raw SSH cause stays in the detail. → Task 1, `TestInstanceUpdateEditRestoreFailureSSH`.
2. **Refresh race: the recovered instance reads as Running** (something started it between restore failure and refresh): live values win — covered by `refreshInstance`'s existing, already-tested semantics; the current fake cannot produce the race through the real flow, so no dedicated test (Task 1 step 1e rules this out with a ledger ruling).
3. **Recovered state is well-formed for the next Read/destroy**: a Read on the recovered state succeeds (convergence proof, mirrors the create feature's `...StateReadable`). → Task 1, `TestInstanceUpdateEditRestoreFailureStateReadable`.
4. **Edit failure on a VM that was never running**: no start attempt, detail unchanged. → Task 2, `TestInstanceUpdateEditErrorStoppedInstance`.
5. **Degraded power restore after edit failure**: degraded-start warning, not an error, detail says degraded. → Task 2, `TestInstanceUpdateEditErrorRestoreDegraded`.

## Context for the implementer

- Reuse helpers: `updateRequest`, `updateResponse`, `instanceAttrs`, `configureResource`, `newInstanceClient`, `newFakeInstanceService`, `baseInstance`, `errFakeOp` (fakes in `internal/provider/fakes_test.go`); `recoveredModel` (added by the previous feature, `resource_instance_test.go`) reads a Create response state — for Update responses inline the same `resp.State.Get` pattern (the helper is typed to `*resource.CreateResponse`).
- Fake behaviors that matter: `StopInstance` flips the fake instance to Stopped; `StartInstance` flips to Running on success (and on `startErr`+`startDegraded`); `EditInstance` returns `editErr` first, then `errEditRunning` if the fake instance is Running; `svc.calls` records every call in order.
- `scalarEditChanged` does NOT include `running` — a running-only diff goes through `applyRunning`, never the edit path (this is what makes point-2 convergence re-edit-free).
- `startInstanceWithTolerance` returns `(degraded=true, nil)` when start failed but the VM is running, `(false, err)` otherwise (re-inspection failure also yields the error).
- `statusRunning` is the existing provider constant for the "Running" status comparison.

## Verified ground facts (do not re-derive; re-verify only if a step fails)

- Framework v1.19.0 persists Update state set alongside an error diagnostic: `server_updateresource.go` assigns `resp.NewState = &updateResp.State` unconditionally (line ~154); the null-state check only fires when there are NO error diagnostics. Same mechanism as the create feature (verified for create in the previous feature's design).
- `applyEdit` (`internal/provider/resource_instance.go:1037`): ListInstance pre-fetch → `editConfigFromPlan` → `editListEntries` → `editNeeded` guard → `stopForEdit` → `svc.EditInstance` → `restoreRunning` → lifecycle. The restore-failure branch today: `serviceError(err, "Unable to Update Instance Power State")` + return (no state write). The edit-failure branch: `serviceError(err, "Unable to Edit Instance")` + return.
- Existing tests hitting the changed paths (must be updated): `TestInstanceUpdateEditRestoreError` (`resource_instance_test.go:1609`, fake instance Stopped, `startErr` set) and `TestInstanceUpdateEditError` (:1634, `baseInstance()` = Running, `editErr` set).
- `updateResponse` starts from an all-null state in unit tests (`nullState`), so recovery tests assert the state recovery writes, not prior-state preservation.
- Extracting the two failure branches into helpers keeps `applyEdit` under funlen (each branch shrinks from ~7 to ~5 lines).

## Task order

1. Task 1 — Point 2: restore-failure recovery (dedicated error + truthful state).
2. Task 2 — Point 1: edit-failure best-effort power restore.
3. Task 3 — ROADMAP Next → Done + final gates.

---

### Task 1: Restore-failure recovery (point 2)

**Files:**
- Modify: `internal/provider/resource_instance.go` (`applyEdit` restore branch; new `recoverAfterFailedRestore` next to `recoverPartialCreate`)
- Modify: `internal/provider/test_consts_test.go` (new summary constant)
- Test: `internal/provider/resource_instance_test.go`

**Interfaces:**
- Consumes: `startInstanceWithTolerance`, `refreshInstance`, `qualifyResourceID`, `hostFromModel` (all existing).
- Produces: `recoverAfterFailedRestore(ctx context.Context, svc domain.InstanceService, model *InstanceModel, name string, cause error, resp *resource.UpdateResponse)`; constant `testSummaryRestartFailed = "Instance Updated but Restart Failed"`.

- [ ] **Step 1: Write the failing tests**

  a. Add to `test_consts_test.go`: `testSummaryRestartFailed = "Instance Updated but Restart Failed"` (keep the const block gofmt-aligned).

  b. Update `TestInstanceUpdateEditRestoreError` (setup unchanged: fake instance Stopped, `svc.startErr = errFakeOp`, plan `cpus=8, running=true`, state `running=false`): keep the error assertion; assert a diagnostic with `Summary() == testSummaryRestartFailed`; `resp.State.Raw` not null; read the state back (`resp.State.Get` into `limaProvider.InstanceModel`): `Running` false, `CPUs.ValueInt64() == 8` (the applied plan value), `ID` known. Update the comment: the failed restart now records truthful state.

  c. New `TestInstanceUpdateEditRestoreFailureRefreshFails`: same setup plus `svc.listErr = errFakeOp` (best-effort refresh fails). Assert: error diagnostic with the recovery summary; state not null; `Running` false; `CPUs == 8`.

  d. New `TestInstanceUpdateEditRestoreFailureSSH`: `svc.startErr = fmt.Errorf("ssh: exit 255: %w", domain.ErrSSHTransport)` instead of `errFakeOp`. Assert: recovery summary error whose detail contains "ssh: exit 255"; state not null.

  e. **Dropped (ruling, ledger it):** the refresh-race-shows-Running case cannot be produced with the current fake through the real flow (the fake's status flips are driven by the same calls), and `refreshInstance`'s "live values win" semantics are already proven by existing tests. No test; record the ruling in the ledger.

  f. New `TestInstanceUpdateEditRestoreFailureStateReadable`: same setup as (b); after the recovered Update, feed `resp.State` into `res.Read` (`resource.ReadRequest{State: resp.State}` + a `&resource.ReadResponse{State: resp.State}`); assert Read has no error diagnostics.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/provider/... -run "TestInstanceUpdateEditRestore|TestInstanceUpdateEditRestoreFailure" -count=1`
Expected: FAIL — old behavior gives the generic "Unable to Update Instance Power State" summary and null state.

- [ ] **Step 3: Implement `recoverAfterFailedRestore` + wire it**

In `applyEdit`, replace the restore-failure branch body with:

```go
degraded, err := r.restoreRunning(ctx, svc, name, plan.Running, state.Running)
if err != nil {
    r.recoverAfterFailedRestore(ctx, svc, &plan, name, err, resp)

    return
}
```

New helper next to `recoverPartialCreate` (compute the ID with `qualifyResourceID(hostFromModel(model.Host), name)` — same value `ApplyInstance` sets, and independent of `state.ID` being populated in the test harness; the design doc's "copy state.ID" is equivalent in production):

```go
// recoverAfterFailedRestore records truthful state after the edit was applied
// but the power-state restore failed: the plan model (the config WAS applied)
// with running=false plus a best-effort refresh (live values win when
// readable), and a dedicated error naming the remedies. The framework
// persists state set alongside an error diagnostic.
func (r *instanceResource) recoverAfterFailedRestore(
    ctx context.Context, svc domain.InstanceService, model *InstanceModel, name string,
    cause error, resp *resource.UpdateResponse,
) {
    model.ID = types.StringValue(qualifyResourceID(hostFromModel(model.Host), name))
    model.Running = types.BoolValue(false)
    r.refreshInstance(ctx, svc, model)
    resp.State.Set(ctx, model)

    resp.Diagnostics.AddError(
        "Instance Updated but Restart Failed",
        fmt.Sprintf("The Lima instance %q was edited, but the restart after the edit failed: %s. "+
            "The instance is recorded in state as stopped, so the next apply retries the start "+
            "and 'tofu destroy' removes it.", name, cause),
    )
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/provider/... -run "TestInstanceUpdate" -count=1`
Expected: PASS (including the updated `TestInstanceUpdateEditRestoreError`).

- [ ] **Step 5: Convergence test**

New `TestInstanceUpdateEditRestoreFailureConverges`: first Update as in (b) (restore fails, state recovered with `cpus=8, running=false`); then clear `svc.startErr = nil` and run a second Update with plan `cpus=8, running=true` and state `cpus=8, running=false` (the recovered values). Assert: second Update has NO error diagnostics; `svc.calls` contains `StartInstance` after the recovery and `EditInstance` appears exactly once across both Updates (no re-edit — `scalarEditChanged` ignores `running`).

Run: `go test ./internal/provider/... -run TestInstanceUpdateEditRestoreFailureConverges -count=1`
Expected: PASS.

- [ ] **Step 6: Gates + commit**

```
make lint
make test_unit
git add -A && git commit -m "feat: record truthful state when the post-edit restart fails"
```

---

### Task 2: Edit-failure best-effort power restore (point 1)

**Files:**
- Modify: `internal/provider/resource_instance.go` (`applyEdit` edit branch; new `reportEditFailure` + `restorePowerAfterEditFailure`)
- Test: `internal/provider/resource_instance_test.go`

**Interfaces:**
- Consumes: `startInstanceWithTolerance`, `addDegradedStartWarning`, `serviceError`, `statusRunning` (all existing).
- Produces: `reportEditFailure(ctx context.Context, svc domain.InstanceService, inst domain.Instance, name string, cause error, resp *resource.UpdateResponse)`; `restorePowerAfterEditFailure(ctx context.Context, svc domain.InstanceService, inst domain.Instance, name, detail string) (string, bool)`.

- [ ] **Step 1: Write the failing tests**

  a. Update `TestInstanceUpdateEditError` (setup unchanged: `baseInstance()` Running, `svc.editErr = errFakeOp`): keep the error assertion; assert `svc.calls` contains `StartInstance` (the best-effort restore) and the error detail contains "Power state was restored".

  b. New `TestInstanceUpdateEditErrorRestoreDegraded`: `svc.editErr = errFakeOp`, `svc.startErr = errFakeOp`, `svc.startDegraded = true`, fake instance Running. Assert: error diagnostic (the edit error) whose detail contains "degraded"; a degraded-start WARNING diagnostic present (`addDegradedStartWarning` summary "Instance Started in Degraded State").

  c. New `TestInstanceUpdateEditErrorRestoreFails`: `svc.editErr = errFakeOp`, `svc.startErr = errFakeOp` (not degraded), fake instance Running. Assert: error detail contains "could not be restored"; no degraded warning.

  d. New `TestInstanceUpdateEditErrorStoppedInstance`: fake instance Stopped before the edit (`stopped := baseInstance(); stopped.Status = instanceStatusStopped`), `svc.editErr = errFakeOp`. Assert: error present; `svc.calls` does NOT contain `StartInstance`; detail does NOT contain "Power state".

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/provider/... -run "TestInstanceUpdateEditError" -count=1`
Expected: FAIL — no restore happens today.

- [ ] **Step 3: Implement the helpers + wire**

In `applyEdit`, replace the edit-failure branch with:

```go
err = svc.EditInstance(ctx, name, editCfg)
if err != nil {
    r.reportEditFailure(ctx, svc, inst, name, err, resp)

    return
}
```

New helpers next to `recoverAfterFailedRestore`:

```go
// reportEditFailure turns an EditInstance failure into a diagnostic: when the
// VM was stopped for the edit, its original power state is best-effort
// restored first and the detail says what happened. Prior state is preserved
// (the config was not applied).
func (r *instanceResource) reportEditFailure(
    ctx context.Context, svc domain.InstanceService, inst domain.Instance, name string,
    cause error, resp *resource.UpdateResponse,
) {
    sum, detail := serviceError(cause, "Unable to Edit Instance")
    detail, degraded := r.restorePowerAfterEditFailure(ctx, svc, inst, name, detail)
    resp.Diagnostics.AddError(sum, detail)

    if degraded {
        addDegradedStartWarning(&resp.Diagnostics, name)
    }
}

// restorePowerAfterEditFailure best-effort returns the VM to its original
// power state after a failed edit: the VM was stopped for the edit, so when
// the pre-fetch showed it running, start it again. Returns the detail extended
// with what happened to power, and degraded when the start was degraded.
func (r *instanceResource) restorePowerAfterEditFailure(
    ctx context.Context, svc domain.InstanceService, inst domain.Instance, name, detail string,
) (string, bool) {
    if !strings.EqualFold(inst.Status, statusRunning) {
        return detail, false
    }

    degraded, startErr := startInstanceWithTolerance(ctx, svc, name)

    switch {
    case startErr != nil:
        return detail + ". Power state could not be restored: the instance is stopped", false
    case degraded:
        return detail + ". Power state was restored in a degraded state", true
    default:
        return detail + ". Power state was restored", false
    }
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/provider/... -run "TestInstanceUpdate" -count=1`
Expected: PASS.

- [ ] **Step 5: Gates + commit**

```
make lint
make test_unit
git add -A && git commit -m "feat: restore power state when an in-place edit fails"
```

---

### Task 3: ROADMAP + final gates

- [ ] **Step 1: ROADMAP**

Move the "**`RestartAfterEditError`**" bullet from **Next** to **Done** (newest first, formatting matching prior items): dedicated "Instance Updated but Restart Failed" diagnostic + truthful state (plan values + `running=false` + best-effort refresh) on post-edit restart failure, converging without re-edit; edit failures best-effort restore the original power state with the detail saying what happened. Note: no domain sentinel — resource-local flow.

- [ ] **Step 2: Final gates**

```
make lint
make test_unit
make test_acc
make docs-check
```

`make test_acc` must pass (no acceptance test added — forcing an edit-then-restart failure against real Lima is not hermetically possible; unit + fakes prove the behavior). `make docs-check` stays clean (no schema changes).

- [ ] **Step 3: Commit**

```
git add -A && git commit -m "docs: mark restart-after-edit recovery done"
```

---

## Left to the builder (pinned behaviour, free choice of shape)

- Exact diagnostic wording beyond the pinned summary ("Instance Updated but Restart Failed") and the required detail content (instance name, cause text, recorded-stopped fact, next-apply retry, destroy remedy; for point 1: restored / degraded / could-not-restore).
- Test (e) in Task 1 (refresh-race-shows-Running): the current fake cannot produce the race through the real flow; dropping it with a ledger ruling is preferred over adding a fake knob.
- Whether the two new helpers live in `resource_instance.go` or a helper file.

## Out of scope (explicit)

- Domain sentinel / `RestartAfterEditError` error type (approach C, rejected — dead code).
- `applyRunning` (power-only) failures and `stopForEdit` failures — prior state already truthful.
- Automatic retry within the same apply beyond the best-effort power restore.
- Disk/network resources (no edit orchestration there).