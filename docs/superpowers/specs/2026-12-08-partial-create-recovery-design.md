# Design: partial create recovery

Date: 2026-12-08
Status: approved (approach A, operator: "Siga com o recomendado")
Roadmap: Next → second item ("Partial create recovery")

## Intent

Today, when `limactl create` succeeds but a post-create step fails, the VM
is orphaned: the resource reports an error and returns WITHOUT writing state,
so `tofu destroy` cannot clean it up and the user must find and delete it by
hand (`limactl delete`). The two failure points after a successful create:

1. `Service.CreateInstance` → `applyCreateControls` (protect / autostart
   side effects) fails after `Controller.CreateInstance` succeeded;
2. the resource's `startIfRunning` fails (start error with the instance not
   running — the degraded-start case is already tolerated with a warning).

This feature keeps the instance in state (best-effort) with an explanatory
error, so destroy can clean it up and the next apply converges.

## Goals

- A post-create failure records the instance in state with truthful values
  (`running=false`) plus a descriptive error naming the failed step.
- The next apply converges: Update retries the failed step (protect flag via
  `applyProtected`, start via the power-state path).
- `tofu destroy` cleans up (Delete already tolerates `ErrInstanceNotFound`).
- No false positives: a create failure (including "instance already exists")
  never touches state — recording an externally-created instance would make a
  future `destroy` delete someone else's VM.
- 100% unit coverage on new code; no schema changes (no docs regen).

## Non-goals

- Disk/network orphaning (`waitForDiskPresence` after create) — analogous
  problem, separate follow-up.
- Update-path orchestration failures (stop → edit → restore) — that is the
  `RestartAfterEditError` roadmap item.
- Automatic retry within the same apply.
- Recovery for failures before `limactl create` succeeds (nothing to record).

## Constraints

- Provider imports only `internal/domain`; the sentinel lives in
  `internal/domain/errors.go` with a `internal/lima` alias (SSH-diagnostics
  precedent).
- Truthful state: `running=false` whenever start failed; live values win when
  the best-effort refresh succeeds.
- No `//nolint:`; `make lint` green; backward compatible (no state upgrade).

## Approaches considered

1. **`ErrPostCreateFailure` sentinel (chosen).** The service marks
   `applyCreateControls` failures with a new domain sentinel (dual-`%w`
   wrapping keeps the original error inspectable); the resource recovers only
   when `errors.Is` matches, or when start failed after a successful create
   (certainty the VM belongs to this apply). No existence probe, no false
   positives.
2. **Existence check after any create-phase error.** Simpler (no service
   change) but cannot distinguish "create failed, name already taken by an
   external instance" from "created, post-create step failed" — the provider
   would record the external instance in state. Rejected: the destroy hazard
   outweighs the saved ListInstance call.

## Design

- `domain.ErrPostCreateFailure` (+ `lima` alias): "instance was created but a
  post-create step failed".
- `Service.CreateInstance`: wrap the `applyCreateControls` error as
  `fmt.Errorf("%w: %w", ErrPostCreateFailure, err)` (Go 1.20+ dual wrapping;
  `errors.Is` sees both the sentinel and the underlying cause).
- Resource `Create`:
  - `createInstance` error → recover when `errors.Is(err,
    domain.ErrPostCreateFailure)`, otherwise the current error path;
  - `startIfRunning` error → recover (create succeeded moments earlier).
- Recovery (`recoverPartialCreate`): best-effort `refreshInstance` (errors
  swallowed — the instance may be unreadable), force `running=false`,
  `resp.State.Set`, then `AddError` with a step-specific summary/detail: the
  instance was created, the step failed, it is recorded in state so
  `tofu destroy` removes it, and the next apply retries the step.
- State values: plan model + live refresh (`ApplyInstance`) when it succeeds;
  `id`/`host`/`name` are always known. When the refresh fails the plan values
  remain — acceptable because an unreadable instance is almost certainly gone,
  and Delete tolerates not-found.
- Framework mechanism verified against terraform-plugin-framework v1.19.0
  source: `server_createresource.go` assigns `resp.NewState = &createResp.State`
  unconditionally and only errors on null state when there are NO error
  diagnostics — state set alongside an error diagnostic is persisted by
  terraform core (the framework's own "Missing Resource State After Create"
  diagnostic recommends importing the created resource; this feature
  automates that guidance).

## Left to the builder

- Exact diagnostic summaries/details wording (must name the failed step and
  the destroy/next-apply remedies).
- Whether recovery lives in `resource_instance.go` or a helper file.
- Test structure/names (fake instance service; cover: protect-failure
  recovery, start-failure recovery, plain create failure stays stateless,
  already-exists-style create failure stays stateless, convergence of the
  recorded state).