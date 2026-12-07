# Design: `running` attribute for `lima_instance`

**Date:** 2026-12-07
**Status:** Approved in conversation (operator: "Pode seguir")

## Intent and why

`limactl create` leaves the VM **stopped**, and the provider never starts it:

- `lifecycle_command.on_create` always fails with a warning right after create,
  because `limactl shell --tty=false` rejects stopped instances. With `autostart`
  the VM only boots at the next host login, so `on_create` is useless in practice.
- There is no way to start/stop the VM from Terraform at all. `autostart`
  (`limactl autostart enable`) only registers a launchd entry — it does not boot
  the VM (`RegisterToStartAtLogin` never calls `launchctl bootstrap`).

The `running` attribute gives an explicit, declarative start/stop signal,
independent of `autostart` and `lifecycle_command`.

## Goals

- `running = true` starts the VM at create — **before** `on_create` runs — and on
  update when the value changes.
- `running = false` stops the VM on update when the value changes.
- Drift detection: refresh mirrors the live VM power state into `running`.
- Unset `running` preserves today's behavior (VM born stopped, zero side effects).

## Non-goals

- No change to `autostart` or `lifecycle_command` semantics.
- No new domain/service capabilities: `domain.InstanceStarter`
  (`StartInstance`/`StopInstance`) already exists and is implemented by
  `lima.Service`; `domain.InstanceService` embeds `InstanceStarter`.
- No partial-create recovery (pre-existing limitation, same class as
  protect/autostart side-effect failures).

## Constraints

- All Lima CLI interaction flows through Controller → Service; the resource calls
  `domain.InstanceService` methods only.
- Project test conventions: `helpers.SkipTestUnit(t)`/`helpers.SkipTestAcc(t)` as
  the first line, `t.Parallel()`, helpers call `t.Helper()`. `make lint` must pass
  (golangci-lint v2, no `//nolint:`).
- Follow the existing control-attribute pattern (`protected`): Optional + Computed
  bool, refreshed from live state, applied in Update via a `apply*` helper that
  compares plan vs state.

## Approaches considered

1. **Service-side create start** — add `cfg.Running` and start inside
   `applyCreateControls` (like `protected`/`autostart`). Rejected:
   `CloneInstance` does **not** call `applyCreateControls` (service.go:311 vs 336),
   so cloned instances would silently ignore `running`.
2. **Resource-side start** — the resource starts the VM after `createInstance`
   (which already covers both create and clone paths). Keeps runtime-state
   orchestration in the resource (mirrors `applyProtected`/`applyAutostart` on
   update) and makes the create → start → `on_create` ordering explicit.
   **Chosen.**
3. **`--start` flag on `ExecInInstance`** — boot the VM as a side effect of
   running lifecycle commands. Rejected: hides power-state management inside
   command execution and would also restart VMs for `on_update`.

## Design

### Schema

`running` — `schema.BoolAttribute{Optional: true, Computed: true}` with a new
constant `attrRunning = "running"`. Description states the desired power state
and that `on_create` requires it to be `true`. Mirrors `protected`.

### Model

`InstanceModel.Running types.Bool \`tfsdk:"running"\``. `ApplyInstance` derives it
from the live status: running iff the status matches `"Running"`, compared
case-insensitively (`strings.EqualFold`). Lima status values are capitalized
(`Running`, `Stopped`, `Broken`, `Installing`, `Uninitialized` —
`pkg/limatype/lima_instance.go`); the case-insensitive comparison also tolerates
lowercase fixtures in unit fakes. Builder's call.

### Create flow

```
createInstance (create or clone; VM stopped)
→ if knownBool(model.Running) && model.Running.ValueBool():
      service.StartInstance   // error → AddError "Unable to Start Instance"
→ execLifecycleOnCreate      // VM is up when running = true
→ refreshInstance → resp.State.Set
```

`limactl start` is synchronous and `Service.StartInstance` applies the configured
`StartTimeout`, so the VM is up when `on_create` runs. Start failure fails the
create (same class as existing protect/autostart side-effect failures).

### Update flow

New `applyRunning(ctx, name string, plan, state types.Bool) error`, identical in
shape to `applyProtected`/`applyAutostart`: skip when either side is unknown/null
or equal; `plan == true` → `StartInstance`, `false` → `StopInstance`; errors
wrapped with `fmt.Errorf`. Order inside Update:

```
applyProtected → applyAutostart
→ [if instanceEditChanged:
     stopForEdit → EditInstance → restoreRunning → execLifecycleOnUpdate]
→ [else: applyRunning]
→ refreshInstance
```

**Edit/power interaction (corrected after review).** An earlier revision of this
spec claimed `limactl edit` was power-state independent and placed `applyRunning`
before the edit block. That is false: Lima's `limactl edit` refuses running
instances (`cmd/limactl/edit.go`: `inst.Status == StatusRunning` →
"cannot edit a running instance"), and `limactl stop` refuses stopped instances
(`pkg/instance.StopGracefully` errors when `Status != Running`). With
`running = true` the provider itself leaves VMs running, so editing an edit
attribute while `running = true` (steady state, or a false→true transition in the
same apply) would fail permanently — and unrecoverably by retry, since
`limactl start` on a running instance is a no-op success.

Resolution: when `instanceEditChanged`, the resource orchestrates
stop → edit → restore:

- `stopForEdit`: `ListInstance` for the live status; if running, `StopInstance`.
  The live check is required because `limactl stop` fails on stopped instances.
- `EditInstance` runs against a stopped VM.
- `restoreRunning`: start the VM when the desired power state is true —
  `plan.Running` when known, else `state.Running` (so an edit does not silently
  leave a previously running VM stopped). Delegates to `startIfRunning`.
- `execLifecycleOnUpdate` runs after the final power state, as before.

When no edit attribute changed, `applyRunning` (plan vs state) handles the pure
power change, so start/stop is issued exactly once per apply.

### Read/refresh

`ApplyInstance` sets `Running` from `inst.Status` (drift detection): a VM stopped
outside Terraform shows `running = false` in state, and the next plan proposes to
start it when config says `true`. `status` (computed string) remains the observed
raw state; `running` is the desired/controlled state.

### Documented interaction

For `lifecycle_command.on_create` to succeed, set `running = true`. Warning
behavior for stopped VMs is unchanged.

## Decisions (made in conversation)

- Unset `running` → do not start (preserve current behavior). Operator approved.
- `running = false` stops the VM (declarative semantics, like
  `docker_container.running`). Operator approved.
- Drift detection via refresh (follows the `protected` pattern). Operator approved.

## Left to the builder

- Exact status comparison helper/placement (case-insensitive "Running").
- Unit tests: `applyRunning` (start/stop/no-op/error cases, via
  `fakeInstanceService` call recording), create-time start (running
  true/false/unset/start-error), refresh derivation of `Running` from status
  (running/stopped/case-insensitive), schema presence.
- The test fake must model Lima's edit constraint: `fakeInstanceService.EditInstance`
  fails when the stored instance status is `Running`, so the stop→edit→restore
  ordering is guarded by tests rather than assumed.
- Steady-state edit test: `running = true` unchanged + edit attribute change must
  succeed (stop → edit → restore), not fail.
- Error message strings for start/stop failures.

## Acceptance-test decision

No new provider-level acceptance test. Rationale: the repo keeps **all**
acceptance tests in `internal/lima` (library level) — `internal/provider` has
none. The end-to-end composition is already acc-proven against real Lima:
`TestAccInstanceStartStop` (start/stop work) and `TestAccInstanceExecInInstance`
(start → immediately exec succeeds; stopped → exec rejected). The provider
orchestration (when to call start/stop, `on_create` ordering, refresh
derivation) is covered by unit tests with call-recording fakes. Building
provider-level acc infra would duplicate existing coverage and break the repo
convention.