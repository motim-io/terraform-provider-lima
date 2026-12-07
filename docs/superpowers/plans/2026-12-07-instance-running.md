# `lima_instance.running` Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a declarative `running` bool attribute to `lima_instance` that starts/stops the VM from Terraform, independent of `autostart` and `lifecycle_command`, and fixes `on_create` so it runs against a booted VM.

**Architecture:** Resource-level orchestration. A new `Optional+Computed` bool attribute `running` is applied in the resource: on create, `startIfRunning` boots the VM (after `createInstance`, before `on_create`); on update, `applyRunning` starts/stops when the value changes (grouped with the other CLI-control applies); on refresh, `ApplyInstance` derives `running` from the live Lima `status` for drift detection. No changes to `domain.InstanceConfig` or the Lima service layer — `domain.InstanceStarter` (`StartInstance`/`StopInstance`) already exists.

**Tech Stack:** Go, terraform-plugin-framework, golangci-lint v2.

**Spec:** `docs/superpowers/specs/2026-12-07-instance-running-design.md`

## Global Constraints

- All Lima CLI interaction flows through Controller → Service; the resource calls only `domain.InstanceService` methods (`StartInstance`, `StopInstance`). Do not shell out or touch `~/.lima`.
- Test conventions: `helpers.SkipTestUnit(t)` as the **first** line of every unit test, `t.Parallel()` immediately after, and every test helper calls `t.Helper()` first.
- `make lint` must pass (gofmt + golangci-lint v2, ~130 linters). **No `//nolint:` directives.** Do not edit `.golangci.yaml`.
- `wrapcheck`: wrap service errors with `fmt.Errorf("...: %w", err)`; no bare returns of foreign errors.
- `noinlineerr`: no inline `if err := ...; err != nil` — declare `err` then check.
- Unit tests run with `TF_TEST_TARGET=unit go test ./internal/...`. Full suite + coverage: `make test_unit`.
- Preserve current behavior when `running` is unset: the VM is born stopped and nothing is started.

## Review Focus

These are the input classes / failure modes the spec implies that are most likely to bite; each is pinned by a test in the owning task.

1. **`running` unset on create must NOT start the VM** (preserves today's zero-side-effect behavior). → `TestInstanceCreateRunningUnset` (Task 2).
2. **`running = true` on create must start the VM *before* `on_create` runs** (the whole point of the feature). → `TestInstanceCreateRunningStartsBeforeOnCreate` call-order assertion (Task 2).
3. **A failed start on create must fail the create with an error, not a warning** (the VM was created but is not in the desired state). → `TestInstanceCreateRunningError` (Task 2).
4. **A VM stopped outside Terraform must surface `running = false` on refresh** (drift detection). → `TestInstanceReadRunningStopped` (Task 1).
5. **When both an edit attribute and `running` change, `on_update` must run after the power change** (`execLifecycleOnUpdate` lives in the edit block, so `applyRunning` must precede it). → `TestInstanceUpdateRunningWithEdit` call-order assertion (Task 3).

---

### Task 1: `running` read side — schema, model field, refresh derivation

**Files:**
- Modify: `internal/provider/constants.go` (add `attrRunning`, `statusRunning`)
- Modify: `internal/provider/test_consts_test.go` (add `attrRunning`)
- Modify: `internal/provider/model.go` (add `Running` field; derive it in `ApplyInstance`)
- Modify: `internal/provider/resource_instance.go` (schema attribute in `instanceScalarReplaceBoolAttributes`)
- Test: `internal/provider/resource_instance_test.go`

**Interfaces:**
- Consumes: nothing (foundation task).
- Produces:
  - `const attrRunning = "running"` (both `constants.go` package `provider` and `test_consts_test.go` package `provider_test`).
  - `const statusRunning = "Running"` (package `provider`, in `constants.go`).
  - `InstanceModel.Running types.Bool` with tag `tfsdk:"running"`.
  - Schema attribute `running` (`Optional + Computed` bool).
  - `ApplyInstance` sets `model.Running` from `inst.Status`.

- [ ] **Step 1: Write the failing tests**

In `internal/provider/resource_instance_test.go`:

a. Add `attrRunning` to the attribute list checked in `TestInstanceSchema` (the `for _, name := range []string{...}` slice), next to `attrProtected, attrAutostart`.

b. In `TestInstanceRead`, after the `model.Protected` assertion, add (the fake `baseInstance()` has `Status == instanceStatus == "Running"`):

```go
	if !model.Running.ValueBool() {
		t.Error("state running = false, want true (live status is Running)")
	}
```

c. Add a new test for the stopped case:

```go
func TestInstanceReadRunningStopped(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	inst := baseInstance()
	inst.Status = instanceStatusStopped
	svc.instances[instanceName] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(nil)

	resp := readResponse(t, res, attrs)
	res.Read(context.Background(), readRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Running.ValueBool() {
		t.Error("state running = true, want false (live status is Stopped)")
	}
}
```

d. Add a new test pinning the case-insensitive comparison (lowercase fixture):

```go
func TestInstanceReadRunningCaseInsensitive(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	inst := baseInstance()
	inst.Status = "running"
	svc.instances[instanceName] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(nil)

	resp := readResponse(t, res, attrs)
	res.Read(context.Background(), readRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if !model.Running.ValueBool() {
		t.Error("state running = false, want true (status match is case-insensitive)")
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `TF_TEST_TARGET=unit go test ./internal/provider/ -run 'TestInstanceSchema|TestInstanceRead' -v`
Expected: FAIL — `TestInstanceSchema` reports `schema missing attribute "running"`; the `model.Running` references do not compile (field does not exist yet), so the package fails to build.

- [ ] **Step 3: Implement the constants**

In `internal/provider/constants.go`, in the attribute-name `const` block, add next to `attrAutostart`/`attrStatus`:

```go
	attrRunning             = "running"
```

Add a separate constant for the Lima status value (package `provider`):

```go
// statusRunning is the Lima instance status value reported while the VM is up.
const statusRunning = "Running"
```

In `internal/provider/test_consts_test.go`, add to the shared const block:

```go
	attrRunning = "running"
```

- [ ] **Step 4: Implement the model field and refresh derivation**

In `internal/provider/model.go`, add the field to `InstanceModel` immediately after `Autostart`:

```go
	Running               types.Bool   `tfsdk:"running"`
```

In `ApplyInstance`, immediately after the line `model.Status = types.StringValue(inst.Status)`, add:

```go
	model.Running = types.BoolValue(strings.EqualFold(inst.Status, statusRunning))
```

(`strings` is already imported in `model.go`.)

- [ ] **Step 5: Implement the schema attribute**

In `internal/provider/resource_instance.go`, in `instanceScalarReplaceBoolAttributes`, add after the `attrAutostart` entry:

```go
		attrRunning: schema.BoolAttribute{
			Optional:    true,
			Computed:    true,
			Description: "Desired power state. `true` starts the VM (and lets `lifecycle_command.on_create` run against a booted guest); " +
				"`false` stops it. When unset, the VM is left as created (stopped).",
		},
```

- [ ] **Step 6: Run the tests to verify they pass**

Run: `TF_TEST_TARGET=unit go test ./internal/provider/ -run 'TestInstanceSchema|TestInstanceRead' -v`
Expected: PASS (`TestInstanceSchema`, `TestInstanceRead`, `TestInstanceReadRunningStopped`, `TestInstanceReadRunningCaseInsensitive`).

- [ ] **Step 7: Run lint**

Run: `make lint`
Expected: no issues.

- [ ] **Step 8: Commit**

```bash
git add internal/provider/constants.go internal/provider/test_consts_test.go internal/provider/model.go internal/provider/resource_instance.go internal/provider/resource_instance_test.go
git commit -m "feat: add running attribute read side (schema, model, refresh derivation)"
```

---

### Task 2: Create-time start

**Files:**
- Modify: `internal/provider/fakes_test.go` (`fakeInstanceService.StartInstance`/`StopInstance` record calls, honor errors, update status)
- Modify: `internal/provider/resource_instance.go` (new `startIfRunning` method; call it in `Create`)
- Test: `internal/provider/resource_instance_test.go`

**Interfaces:**
- Consumes: `InstanceModel.Running` and `attrRunning` (Task 1); `fakeInstanceService.calls`, `instanceStatus`/`instanceStatusStopped`, `instanceAttrs`, `lifecycleAttrs`, `createRequest`/`createResponse`, `configureResource`, `newInstanceClient`, `errFakeOp` (existing).
- Produces:
  - `func (r *instanceResource) startIfRunning(ctx context.Context, name string, running types.Bool) error` — starts the VM only when `running` is known and `true`; wraps errors as `"start instance: %w"`.
  - `fakeInstanceService.startErr`, `fakeInstanceService.stopErr` error fields; `StartInstance`/`StopInstance` now record `"StartInstance"`/`"StopInstance"` in `calls`, return the corresponding error when set, and flip the stored instance `Status`.

- [ ] **Step 1: Enhance the fake service (test setup)**

In `internal/provider/fakes_test.go`:

a. Add fields to the `fakeInstanceService` struct (next to `enableAutostartErr`/`disableAutostartErr`):

```go
	startErr          error
	stopErr           error
```

and initialize them (`nil`) in `newFakeInstanceService`.

b. Replace the `StartInstance` method:

```go
func (f *fakeInstanceService) StartInstance(_ context.Context, name string) error {
	f.record("StartInstance")

	if f.startErr != nil {
		return f.startErr
	}

	if inst, ok := f.instances[name]; ok {
		inst.Status = instanceStatus
		f.instances[name] = inst
	}

	return nil
}
```

c. Replace the `StopInstance` method:

```go
func (f *fakeInstanceService) StopInstance(_ context.Context, name string) error {
	f.record("StopInstance")

	if f.stopErr != nil {
		return f.stopErr
	}

	if inst, ok := f.instances[name]; ok {
		inst.Status = instanceStatusStopped
		f.instances[name] = inst
	}

	return nil
}
```

- [ ] **Step 2: Write the failing tests**

In `internal/provider/resource_instance_test.go`:

a. `TestInstanceCreateRunning` — running=true starts the VM and state reports it:

```go
func TestInstanceCreateRunning(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{attrRunning: true})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if !slices.Contains(svc.calls, "StartInstance") {
		t.Error("StartInstance should have been called for running = true")
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if !model.Running.ValueBool() {
		t.Error("state running = false, want true")
	}
}
```

b. `TestInstanceCreateRunningStartsBeforeOnCreate` — pins Review Focus #2 (start precedes `on_create`):

```go
func TestInstanceCreateRunningStartsBeforeOnCreate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{attrRunning: true})
	maps.Copy(attrs, lifecycleAttrs("echo created", nil))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	startIdx := slices.Index(svc.calls, "StartInstance")
	execIdx := slices.Index(svc.calls, "ExecInInstance")

	if startIdx == -1 || execIdx == -1 {
		t.Fatalf("expected StartInstance and ExecInInstance calls, got %v", svc.calls)
	}

	if startIdx > execIdx {
		t.Errorf("StartInstance (%d) should run before ExecInInstance (%d)", startIdx, execIdx)
	}
}
```

c. `TestInstanceCreateRunningFalse` and `TestInstanceCreateRunningUnset` — pin Review Focus #1 (no start when false/unset):

```go
func TestInstanceCreateRunningFalse(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{attrRunning: false})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if slices.Contains(svc.calls, "StartInstance") {
		t.Error("StartInstance should not be called for running = false")
	}
}

func TestInstanceCreateRunningUnset(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(nil)

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if slices.Contains(svc.calls, "StartInstance") {
		t.Error("StartInstance should not be called when running is unset")
	}
}
```

d. `TestInstanceCreateRunningError` — pins Review Focus #3 (start failure fails the create):

```go
func TestInstanceCreateRunningError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{attrRunning: true})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected an error diagnostic when StartInstance fails, got none")
	}
}
```

(`slices` and `maps` are already imported in `resource_instance_test.go`.)

- [ ] **Step 3: Run the tests to verify they fail**

Run: `TF_TEST_TARGET=unit go test ./internal/provider/ -run 'TestInstanceCreateRunning' -v`
Expected: FAIL — `TestInstanceCreateRunning` and `TestInstanceCreateRunningStartsBeforeOnCreate` report `StartInstance` was not called (Create does not start the VM yet). The false/unset/error tests pass trivially or fail on the missing error path.

- [ ] **Step 4: Implement `startIfRunning` and wire it into `Create`**

In `internal/provider/resource_instance.go`, add the method after `applyAutostart`:

```go
// startIfRunning starts the VM when running is explicitly true. Used on create
// so lifecycle on_create runs against a booted guest. Unset or false is a no-op.
func (r *instanceResource) startIfRunning(ctx context.Context, name string, running types.Bool) error {
	if !knownBool(running) || !running.ValueBool() {
		return nil
	}

	err := r.service.StartInstance(ctx, name)
	if err != nil {
		return fmt.Errorf("start instance: %w", err)
	}

	return nil
}
```

In `Create`, between the `createInstance` error check and the `execLifecycleOnCreate` call, insert:

```go
	err = r.startIfRunning(ctx, name, model.Running)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Start Instance", err.Error())

		return
	}
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `TF_TEST_TARGET=unit go test ./internal/provider/ -run 'TestInstanceCreate' -v`
Expected: PASS (all `TestInstanceCreate*`, including the new running tests and existing lifecycle/create tests).

- [ ] **Step 6: Run lint**

Run: `make lint`
Expected: no issues.

- [ ] **Step 7: Commit**

```bash
git add internal/provider/fakes_test.go internal/provider/resource_instance.go internal/provider/resource_instance_test.go
git commit -m "feat: start VM on create when running = true, before on_create"
```

---

### Task 3: Update `applyRunning`

**Files:**
- Modify: `internal/provider/resource_instance.go` (new `applyRunning` method; call it in `Update`)
- Test: `internal/provider/resource_instance_test.go`

**Interfaces:**
- Consumes: `attrRunning` (Task 1); fake `StartInstance`/`StopInstance` recording + `startErr`/`stopErr` (Task 2); `applyProtected`/`applyAutostart` shape, `assertAutostartUpdate` pattern, `updateRequest`/`updateResponse` (existing).
- Produces:
  - `func (r *instanceResource) applyRunning(ctx context.Context, name string, plan, state types.Bool) error` — mirrors `applyProtected`/`applyAutostart`: skip when either side is unknown/null or equal; `plan == true` → `StartInstance` (`"start instance: %w"`), `false` → `StopInstance` (`"stop instance: %w"`).

- [ ] **Step 1: Write the failing tests**

In `internal/provider/resource_instance_test.go`:

a. Add a shared helper mirroring `assertAutostartUpdate`:

```go
func assertRunningUpdate(t *testing.T, running bool, expectedMethod string) {
	t.Helper()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrRunning: running})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: !running})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if !slices.Contains(svc.calls, expectedMethod) {
		t.Errorf("%s should have been called", expectedMethod)
	}
}
```

b. Add the update tests:

```go
func TestInstanceUpdateRunning(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	assertRunningUpdate(t, true, "StartInstance")
}

func TestInstanceUpdateRunningStop(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	assertRunningUpdate(t, false, "StopInstance")
}

func TestInstanceUpdateRunningError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrRunning: true})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected a running error diagnostic, got none")
	}
}

func TestInstanceUpdateRunningStopError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.stopErr = errFakeOp
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrRunning: false})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: true})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected a stop error diagnostic, got none")
	}
}
```

c. `TestInstanceUpdateRunningWithEdit` — pins Review Focus #5 (power change precedes `on_update`):

```go
func TestInstanceUpdateRunningWithEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrRunning: true, attrCPUs: 8})
	maps.Copy(planAttrs, lifecycleAttrs(nil, "echo updated"))
	stateAttrs := instanceAttrs(map[string]any{attrRunning: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	startIdx := slices.Index(svc.calls, "StartInstance")
	execIdx := slices.Index(svc.calls, "ExecInInstance")

	if startIdx == -1 || execIdx == -1 {
		t.Fatalf("expected StartInstance and ExecInInstance calls, got %v", svc.calls)
	}

	if startIdx > execIdx {
		t.Errorf("StartInstance (%d) should run before ExecInInstance (%d)", startIdx, execIdx)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `TF_TEST_TARGET=unit go test ./internal/provider/ -run 'TestInstanceUpdateRunning' -v`
Expected: FAIL — `StartInstance`/`StopInstance` are not called by `Update` yet (no `applyRunning`).

- [ ] **Step 3: Implement `applyRunning` and wire it into `Update`**

In `internal/provider/resource_instance.go`, add the method after `applyAutostart` (and after `startIfRunning` from Task 2):

```go
// applyRunning applies the running state change when the plan differs.
func (r *instanceResource) applyRunning(ctx context.Context, name string, plan, state types.Bool) error {
	if !knownBool(plan) || !knownBool(state) || plan.ValueBool() == state.ValueBool() {
		return nil
	}

	if plan.ValueBool() {
		err := r.service.StartInstance(ctx, name)
		if err != nil {
			return fmt.Errorf("start instance: %w", err)
		}

		return nil
	}

	err := r.service.StopInstance(ctx, name)
	if err != nil {
		return fmt.Errorf("stop instance: %w", err)
	}

	return nil
}
```

In `Update`, immediately after the `applyAutostart` error check and **before** the `if instanceEditChanged(&plan, &state)` block, insert:

```go
	err = r.applyRunning(ctx, name, plan.Running, state.Running)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update Instance Power State", err.Error())

		return
	}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `TF_TEST_TARGET=unit go test ./internal/provider/ -run 'TestInstanceUpdate' -v`
Expected: PASS (all `TestInstanceUpdate*`, including the new running tests and existing protection/autostart/edit/lifecycle tests).

- [ ] **Step 5: Run lint**

Run: `make lint`
Expected: no issues.

- [ ] **Step 6: Commit**

```bash
git add internal/provider/resource_instance.go internal/provider/resource_instance_test.go
git commit -m "feat: apply running start/stop on update"
```

---

### Task 4: Full verification

**Files:**
- No new files; verifies Tasks 1–3. (Commit only if a coverage gap requires a fix.)

**Interfaces:**
- Consumes: everything from Tasks 1–3.
- Produces: a green `make lint` + `make test_unit` with the new code covered.

- [ ] **Step 1: Run the full unit suite with race + coverage**

Run: `make test_unit`
Expected: all packages PASS. Note the total coverage percentage.

- [ ] **Step 2: Inspect coverage of the new code**

Run: `go tool cover -func=.coverage.out | grep -E 'startIfRunning|applyRunning|ApplyInstance'`
Expected: `startIfRunning`, `applyRunning`, and `ApplyInstance` at or near 100%. If any branch of the new code is uncovered, add the missing unit test (mirroring the Task 2/3 patterns) and re-run Step 1.

- [ ] **Step 3: Confirm lint is clean**

Run: `make lint`
Expected: no issues.

- [ ] **Step 4: Commit only if fixes were made**

If Step 2 required adding a test:

```bash
git add internal/provider/resource_instance_test.go
git commit -m "test: cover running start/stop branches"
```

Otherwise, no commit — Tasks 1–3 are already committed.