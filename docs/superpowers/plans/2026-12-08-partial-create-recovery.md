# Partial create recovery — implementation plan

Executes the **Next** item of `ROADMAP.md` ("Partial create recovery") per the
approved design `docs/superpowers/specs/2026-12-08-partial-create-recovery-design.md`
(commit `af73f6b`, operator: "Siga com o recomendado"). Tasks land green with
their own conventional commit; the ROADMAP bullet moves **Next → Done** in the
final task ("Sempre seguindo e atualizando o roadmap").

## Context for the implementer

- Repo rules in `AGENTS.md`: provider imports only `internal/domain` (never
  `internal/lima`); all Lima CLI interaction flows through `Controller` →
  `Service`; never write `~/.lima/`; no `//nolint:`; `.golangci.yaml`
  untouched; `make lint` green.
- Lint constraints that bite: cyclop ≤10, funlen ≤60, err113 (wrap static
  sentinels), goconst (3+ identical strings — the recovery detail string is
  used twice at most, fine inline), wsl_v5, exhaustruct (every struct literal
  lists ALL fields — `fakeInstanceService` is built by `newFakeInstanceService()`
  which enumerates every field; a new field must be added there too),
  varnamelen, paralleltest/tparallel, ireturn.
- Provider tests live in package `provider_test` (external). Reuse helpers in
  `internal/provider/helpers_test.go` (`createRequest`, `createResponse`,
  `configureResource`, `newInstanceClient`, `instanceAttrs`) and fakes in
  `internal/provider/fakes_test.go` (`newFakeInstanceService`, `baseInstance`,
  `errFakeOp`). Shared constants in `test_consts_test.go`
  (`instanceName`, `instanceStatus`, `instanceStatusStopped`, `attrRunning`,
  `testSummarySSHTransport`).
- `internal/lima` tests are package `lima_test` (external). Fake CLI doubles:
  `newFakeLimactlWithExit(t, tmpDir, map[string]helpers.ExitCommand{...})`
  (unmatched commands exit 0); command keys `testCmdCreateConfig`,
  `testProtectCmdKey`, `testAutostartCmdKey` in `consts_test.go`; config
  builder `newTestInstanceConfig(func(cfg *lima.InstanceConfig){...})`;
  service builder `newTestService(t, ctrl)` (ConfigRouter nil — the raw cfg
  reaches `applyCreateControls` unchanged).
- Go 1.27.4: dual-`%w` wrapping (`fmt.Errorf("%w: %w", a, b)`) is supported;
  `errors.Is` matches both wrapped errors.
- Coverage: 100% for all NEW code. Every new branch needs a unit test.
- Gates per task: `make lint` + targeted `go test ./internal/... -run <Test>`;
  full `make test_unit` before each commit. Task 3 adds `make test_acc`,
  `make docs-check`.
- Commit style: conventional commits, one per task (messages pinned below).

## Verified ground facts (do not re-derive; re-verify only if a step fails)

- terraform-plugin-framework v1.19.0 persists state set alongside an error
  diagnostic: `server_createresource.go` assigns `resp.NewState =
  &createResp.State` unconditionally after `Resource.Create` returns; the
  null-state check only fires when there are NO error diagnostics. So
  `resp.State.Set` + `AddError` in `Create` = partial state + error, and
  terraform core persists it. (Verified in the module cache.)
- Orphan points after a successful `limactl create`:
  1. `Service.CreateInstance` → `applyCreateControls` (protect/autostart) —
     `internal/lima/service.go:324` (`return s.applyCreateControls(ctx, name, cfg)`);
  2. the resource's `startIfRunning` — `internal/provider/resource_instance.go`
     Create, right after `createInstance`.
  `execLifecycleOnCreate` only warns (no orphan). `CloneInstance` does NOT
  call `applyCreateControls` (out of scope, but start-failure recovery still
  covers clones). `Delete` already tolerates `ErrInstanceNotFound`, so partial
  state is destroy-safe.
- `startInstanceWithTolerance` (resource_instance.go): start error + instance
  NOT running → error ("start instance: %w"); start error + running → degraded
  (warning, no error). So the `startIfRunning` error path guarantees the VM is
  not running → `running=false` is truthful.
- `refreshInstance` (resource_instance.go:1100) swallows ListInstance errors
  and applies live values via `ApplyInstance` (sets `Running` from status,
  `ID` via `qualifyResourceID(hostFromModel(model.Host), name)`).
- `serviceError` (internal/provider/errors.go:60) gives SSH-transport and
  remote-limactl-not-found errors dedicated summaries; the createInstance
  error path keeps using it. The START-failure path changes to recovery (see
  Task 2 test updates) — the SSH-specific summary no longer applies there.
- Existing tests that hit the start-error path and MUST be updated in Task 2:
  `TestInstanceCreateRunningError` (resource_instance_test.go:472),
  `TestInstanceCreateRunningStartErrorListFails` (:529),
  `TestInstanceCreateSSHTransportError` (:550). All currently assert a plain
  error diagnostic; after the feature they assert recovery (error + state).
- `fakeInstanceService` (fakes_test.go:94) has `createErr` (returned BEFORE
  registering the instance) — insufficient to model "created, then post-create
  step failed" because recovery needs the instance registered for the
  best-effort refresh. Add a `postCreateErr` field (Task 2).
- ROADMAP item text (ROADMAP.md:20-23): "**Partial create recovery** — keep
  the instance in state when a post-create step (start, protect, autostart)
  fails, so destroy can clean it up (best-effort state + an explanatory
  error). Today a failed post-create step leaves the VM orphaned outside
  state."

## Task order

1. Task 1 — domain sentinel + lima alias + service wrapping (`internal/domain`,
   `internal/lima`).
2. Task 2 — resource recovery + fake extension + test updates (`internal/provider`).
3. Task 3 — ROADMAP Next → Done + final gates.

---

## Task 1 — Domain sentinel + lima alias + service wrapping

**Files:** `internal/domain/errors.go`, `internal/lima/types.go`,
`internal/lima/service.go`, `internal/lima/service_test.go`.

**Step 1 — sentinel.** In `internal/domain/errors.go`, inside the instance
group (after `ErrInstanceProtected`), add:

```go
// ErrPostCreateFailure is returned when an instance was created but a
// post-create step (protection or autostart) failed. Consumers match it
// with errors.Is to recover partial state; the underlying cause stays
// inspectable through dual-%w wrapping.
ErrPostCreateFailure = errors.New("lima instance created but a post-create step failed")
```

**Step 2 — alias.** In `internal/lima/types.go`, in the "Sentinel errors"
var block (after `ErrInstanceProtected`), add:

```go
// ErrPostCreateFailure is returned when an instance was created but a
// post-create step failed.
ErrPostCreateFailure = domain.ErrPostCreateFailure
```

**Step 3 — service wrapping.** In `internal/lima/service.go` `CreateInstance`,
replace the final line `return s.applyCreateControls(ctx, name, cfg)` with:

```go
err = s.applyCreateControls(ctx, name, cfg)
if err != nil {
    return fmt.Errorf("%w: %w", ErrPostCreateFailure, err)
}

return nil
```

(`fmt` is already imported; `ErrPostCreateFailure` resolves to the package
alias in the same package.)

**Step 4 — tests.** Add to `internal/lima/service_test.go` near the
`TestServiceCreateInstance*` tests:

```go
// TestServiceCreateInstancePostCreateFailure verifies that a protect failure
// AFTER a successful create is wrapped with ErrPostCreateFailure while the
// underlying cause stays inspectable.
func TestServiceCreateInstancePostCreateFailure(t *testing.T) {
    helpers.SkipTestUnit(t)
    t.Parallel()

    tmpDir := t.TempDir()
    ctrl := newFakeLimactlWithExit(t, tmpDir, map[string]helpers.ExitCommand{
        testCmdCreateConfig: {Output: testOutputCreated},
        testProtectCmdKey:   {Output: "", ExitCode: 1},
    })
    svc := newTestService(t, ctrl)
    cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
        cfg.Protected = true
    })

    err := svc.CreateInstance(t.Context(), testVMName, cfg)
    if !errors.Is(err, lima.ErrPostCreateFailure) {
        t.Errorf("CreateInstance() error = %v, want ErrPostCreateFailure", err)
    }

    if !strings.Contains(err.Error(), "enable protection") {
        t.Errorf("CreateInstance() error = %v, want the underlying cause preserved", err)
    }
}
```

Plus the autostart twin (`cfg.Autostart = true`, failing
`testAutostartCmdKey`, expects "enable autostart" in the message). Name it
`TestServiceCreateInstancePostCreateFailureAutostart`.

Check the test file's existing imports (`errors`, `strings`, `helpers`) and
add any missing ones.

**Step 5 — gates + commit.**

```
make lint
go test ./internal/lima/... -run TestServiceCreateInstancePostCreateFailure -count=1
make test_unit
git add -A && git commit -m "feat: mark post-create control failures with ErrPostCreateFailure"
```

---

## Task 2 — Resource recovery (feature complete)

**Files:** `internal/provider/resource_instance.go`,
`internal/provider/fakes_test.go`, `internal/provider/resource_instance_test.go`.

**Step 1 — fake extension.** In `internal/provider/fakes_test.go`:

- Add field to `fakeInstanceService` (after `createErr`):

```go
// postCreateErr simulates a post-create step failure (protect/autostart in
// the real service): the instance IS registered, then this error is returned.
postCreateErr error
```

- Initialize `postCreateErr: nil` in `newFakeInstanceService()` (exhaustruct).
- In `CreateInstance`, after the instance is registered and before the final
  `return nil`, add:

```go
if f.postCreateErr != nil {
    return f.postCreateErr
}
```

**Step 2 — recovery helper.** In `internal/provider/resource_instance.go`,
next to `refreshInstance`, add:

```go
// recoverPartialCreate records a partially created instance in state after a
// post-create failure. The VM exists (limactl create or clone succeeded
// moments earlier), so the plan model is written to state with running=false
// plus a best-effort refresh (live values win when readable), letting tofu
// destroy clean it up and the next apply converge. The diagnostic names the
// failed step and both remedies.
func (r *instanceResource) recoverPartialCreate(
    ctx context.Context, svc domain.InstanceService, model *InstanceModel, name string,
    cause error, diags *diag.Diagnostics,
) {
    model.ID = types.StringValue(qualifyResourceID(hostFromModel(model.Host), name))
    model.Running = types.BoolValue(false)
    r.refreshInstance(ctx, svc, model)

    diags.AddError(
        "Instance Created but Post-Create Step Failed",
        fmt.Sprintf("The Lima instance %q was created, but a post-create step failed: %s. "+
            "The instance is recorded in state so 'tofu destroy' removes it; "+
            "the next apply retries the failed step.", name, cause),
    )
}
```

Verify `qualifyResourceID` and `hostFromModel` exist with those signatures
(used by `ApplyInstance`, model.go:126). If `diag` is not yet imported in
resource_instance.go, add it (it is used elsewhere in the file).

**Step 3 — wire into Create.** In `Create`:

- The `createInstance` error branch becomes:

```go
err = r.createInstance(ctx, svc, name, cfg)
if err != nil {
    if errors.Is(err, domain.ErrPostCreateFailure) {
        r.recoverPartialCreate(ctx, svc, &model, name, err, &resp.Diagnostics)

        return
    }

    sum, detail := serviceError(err, "Unable to Create Instance")
    resp.Diagnostics.AddError(sum, detail)

    return
}
```

- The `startIfRunning` error branch becomes:

```go
degraded, err := r.startIfRunning(ctx, svc, name, model.Running)
if err != nil {
    r.recoverPartialCreate(ctx, svc, &model, name, err, &resp.Diagnostics)

    return
}
```

Add the `errors` import if missing.

**Step 4 — update the three existing tests.** All three currently assert a
plain error; they now hit the recovery path:

- `TestInstanceCreateRunningError`: keep the error assertion; add
  `if resp.State.Raw.IsNull() { t.Error(...) }` and read the model back
  (`resp.State.Get`) asserting `Running` is `false` and `ID` is known. Update
  the comment: the failed start now recovers partial state.
- `TestInstanceCreateRunningStartErrorListFails`: the re-inspection failure
  must not mask the start failure AND must not prevent recovery — keep the
  error assertion, add state-not-null + running=false assertions.
- `TestInstanceCreateSSHTransportError`: the SSH-specific summary no longer
  applies to the start path (recovery owns the diagnostic now). Assert: an
  error diagnostic whose summary is the recovery summary
  ("Instance Created but Post-Create Step Failed") and whose detail contains
  "ssh: exit 255"; state not null. Rename to
  `TestInstanceCreateSSHTransportStartErrorRecovers` and update the comment.
  Drop the now-unused `testSummarySSHTransport` reference here (the constant
  stays — other tests use it).

**Step 5 — new tests.** Add to `internal/provider/resource_instance_test.go`:

1. `TestInstanceCreatePostCreateFailureRecovers` — `svc.postCreateErr =
   fmt.Errorf("%w: enable protection: %w", domain.ErrPostCreateFailure,
   errFakeOp)`; `svc.createStatus = instanceStatusStopped`. Assert: error
   diagnostic with the recovery summary; detail contains `instanceName` and
   "tofu destroy"; state not null; model read back has `Running=false`,
   known `ID`, known `Name`.
2. `TestInstanceCreatePostCreateFailureRefreshSucceeds` — same setup; the
   fake registers the instance, so the best-effort refresh succeeds. Assert
   state values come from the live instance (e.g. `Status` equals
   `instanceStatusStopped`, `Dir` equals the fake's dir) and `Running=false`.
3. `TestInstanceCreatePlainCreateErrorStaysStateless` — `svc.createErr =
   errFakeOp` (no sentinel). Assert: error diagnostic ("Unable to Create
   Instance" summary via serviceError default), `resp.State.Raw.IsNull()`.
4. `TestInstanceCreateAlreadyExistsStaysStateless` — `svc.createErr =
   errors.New("cannot create instance: instance \"" + instanceName + "\"
   already exists")`. Assert: error, state null (the false-positive guard:
   an externally-created instance must never enter state).
5. `TestInstanceCreatePostCreateFailureStateReadable` — recovery via
   `postCreateErr`, then feed `resp.State` into a Read
   (`resource.ReadRequest{State: resp.State}` + `readResponse`-style flow)
   and assert Read succeeds without error (the recorded state is well-formed
   and the instance is discoverable — convergence proof for the next apply).

Follow the file's existing assertion style (slices.ContainsFunc over
`resp.Diagnostics`, `resp.State.Get(context.Background(), &model)`).

**Step 6 — gates + commit.**

```
make lint
go test ./internal/provider/... -run "TestInstanceCreate" -count=1
make test_unit
git add -A && git commit -m "feat: recover partial instance state after post-create failure"
```

---

## Task 3 — ROADMAP + final gates

**Step 1 — ROADMAP.** Move the "Partial create recovery" bullet from **Next**
to **Done** in `ROADMAP.md`, keeping the Done-section formatting used by the
previous items (one-line summary + commit reference style matching the file).

**Step 2 — final gates.**

```
make lint
make test_unit
make test_acc
make docs-check
```

`make test_acc` must pass with no regressions (no acceptance test is added —
forcing a protect/autostart failure against real Lima is not hermetically
possible; unit + fake-CLI coverage proves the behavior, per the design's
"100% unit coverage on new code" goal). `make docs-check` must stay clean —
the feature adds no schema changes.

**Step 3 — commit.**

```
git add -A && git commit -m "docs: mark partial create recovery done"
```

---

## Left to the builder (pinned behaviour, free choice of shape)

- Exact diagnostic wording beyond the pinned summary
  ("Instance Created but Post-Create Step Failed") and the required detail
  content (instance name, cause text, "tofu destroy" remedy, next-apply
  remedy).
- Whether `recoverPartialCreate` stays a method or becomes a free function
  (it uses no receiver fields; method keeps symmetry with `refreshInstance`).
- Test helper extraction if the five new tests grow repetitive.

## Out of scope (explicit)

- Disk/network orphaning (`waitForDiskPresence` after create) — separate
  follow-up.
- Update-path orchestration failures (stop → edit → restore) — the
  `RestartAfterEditError` roadmap item.
- Automatic retry within the same apply.
- Recovery for failures before `limactl create` succeeds (nothing to record).
- `CloneInstance` post-create controls (Lima clone applies none).