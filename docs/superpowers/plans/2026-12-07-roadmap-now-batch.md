# Roadmap Now batch — implementation plan

Executes the five **Now** items of `ROADMAP.md` (reprioritized 2026-12-07),
per operator approval of `docs/superpowers/specs/2026-12-07-roadmap-now-batch-design.md`
("Ok. Pode seguir"). Each task lands green with its own commit and moves its
ROADMAP bullet from **Now** to **Done** in the same commit (operator: "Sempre
seguindo e atualizando o roadmap"). Task 6 is the final gate sweep.

## Context for the implementer

- Repo rules in `AGENTS.md`: provider depends only on `internal/domain`
  (never `internal/lima`); no `//nolint:`; `make lint` must pass.
- All provider tests live in package `provider_test` (external). Private
  symbols are exposed through `internal/provider/export_test.go` (package
  `provider`). Test helpers (`configureRequestFor`, `stateWith`, `tfsdkPlan`,
  `planValue`, `nullState`, `assertDiagDetail`, fake services) already exist —
  reuse them.
- `t.Setenv` forbids `t.Parallel()`. Env tests must NOT call `t.Parallel()`.
  Ambient env can leak into other tests: guard tests that assert "no value"
  with `clearProviderEnv(t)` (defined in Task 1).
- Framework is terraform-plugin-framework v1.19.0. Its `Describer` interface
  is `Description(context.Context) string` + `MarkdownDescription(context.Context) string`
  (no `markdown bool` argument).
- Gates per task: `make lint` + targeted `go test ./internal/... -run <Test>`;
  full `make test_unit` before each commit. Final gate (Task 6): `make lint`,
  `make test_unit` (100% coverage), `make test_acc`, `make docs-check`,
  examples validation.
- Commit style: conventional commits, one per task.

## Task order

1. Env-driven provider configuration (+ `LIMA_HOME` fallback)
2. Disk grow-only plan modifier
3. Degraded-start tolerance
4. Dedicated `ErrSSHTransport` diagnostics
5. Examples validation in CI
6. Final gates + coverage verification

Tasks are independent; the order is smallest-risk-first.

---

## Task 1 — Environment-driven provider configuration

> **Done** — commit `81d7aab`. Deviation: `clearProviderEnv` helper replaced
> by direct `t.Setenv` calls (the `paralleltest` linter cannot see through
> helpers); `Configure` delegates to `resolveTimeout`/`resolveProviderStrings`
> helpers (funlen); hosts validation runs before env resolution.

Provider attributes win; env vars are fallbacks; then library defaults.
Env names (operator-approved): `TF_LIMA_LIMACTL_PATH`, `TF_LIMA_SSH_PATH`,
`TF_LIMA_TIMEOUT_SECONDS`, `TF_LIMA_START_TIMEOUT_SECONDS`, plus Lima's own
`LIMA_HOME` (no `TF_` prefix). Empty env value = unset. `hosts` map and
per-host `lima_home` are NOT env-configurable (local env must not leak into
remote resolution — design constraint).

### Files

- New `internal/provider/envconfig.go`
- New `internal/provider/envconfig_test.go` (package `provider_test`)
- Edit `internal/provider/export_test.go` (export helpers for tests)
- Edit `internal/provider/provider.go` (`Configure` resolution)
- Edit `internal/provider/provider_configure_test.go` (Configure-level tests)
- Edit `templates/index.md.tmpl` (document env fallbacks) + `make docs`
- Edit `ROADMAP.md` (Now bullet → Done)

### Steps

- [ ] **1a. Write failing tests.**

  `export_test.go` additions:

  ```go
  func StringOrEnv(attr types.String, envKey string) string { return stringOrEnv(attr, envKey) }
  func Int64OrEnv(attr types.Int64, envKey string) (int64, error) { return int64OrEnv(attr, envKey) }
  ```

  `envconfig_test.go` (NOT parallel — uses `t.Setenv`):
  - `TestStringOrEnv`: attribute set wins over env; null attribute falls to
    env; empty env = unset (returns ""); empty attribute value falls to env.
  - `TestInt64OrEnv`: positive attribute wins; null attribute + valid env →
    env value; unset → 0; `"0"` env → 0; malformed (`"abc"`) → error;
    negative (`"-5"`) → error. Assert error fragments name the env key.
  - `TestClearProviderEnv` sanity: after `clearProviderEnv(t)`, all five
    keys read as "" via `os.Getenv`.

- [ ] **1b. Implement `envconfig.go`.**

  ```go
  package provider

  // Environment variable fallbacks for provider attributes. Attributes
  // always win; an empty env value counts as unset. TF_LIMA_* covers the
  // provider's own attributes; LIMA_HOME is Lima's own variable and is
  // honored as-is for the local host default.
  const (
      envLimactlPath         = "TF_LIMA_LIMACTL_PATH"
      envSSHPath             = "TF_LIMA_SSH_PATH"
      envTimeoutSeconds      = "TF_LIMA_TIMEOUT_SECONDS"
      envStartTimeoutSeconds = "TF_LIMA_START_TIMEOUT_SECONDS"
      envLimaHome            = "LIMA_HOME"
  )

  func stringOrEnv(attr types.String, envKey string) string {
      if !attr.IsNull() && !attr.IsUnknown() && attr.ValueString() != "" {
          return attr.ValueString()
      }
      return os.Getenv(envKey)
  }

  func int64OrEnv(attr types.Int64, envKey string) (int64, error) {
      if attr.ValueInt64() > 0 {
          return attr.ValueInt64(), nil
      }
      raw := os.Getenv(envKey)
      if raw == "" {
          return 0, nil
      }
      value, err := strconv.ParseInt(raw, 10, 64)
      if err != nil {
          return 0, fmt.Errorf("invalid %s=%q: %w", envKey, raw, err)
      }
      if value < 0 {
          return 0, fmt.Errorf("invalid %s=%d: must not be negative", envKey, value)
      }
      return value, nil
  }
  ```

  `clearProviderEnv` lives in `envconfig_test.go` (test-only), iterating the
  five keys as string literals (test package cannot see private consts):

  ```go
  func clearProviderEnv(t *testing.T) {
      t.Helper()
      for _, key := range []string{
          "TF_LIMA_LIMACTL_PATH", "TF_LIMA_SSH_PATH",
          "TF_LIMA_TIMEOUT_SECONDS", "TF_LIMA_START_TIMEOUT_SECONDS",
          "LIMA_HOME",
      } {
          t.Setenv(key, "")
      }
  }
  ```

- [ ] **1c. Wire into `Configure` (provider.go).**

  Replace the current timeout/startTimeout/FactoryInput block with env-aware
  resolution. Keep the existing `defaultTimeout`/`defaultStartTimeout`
  fallbacks (0 = default). On `int64OrEnv` error:
  `resp.Diagnostics.AddError("Invalid Lima Provider Configuration", err.Error())`
  and return before calling the factory. `hosts` validation and passthrough
  unchanged. Resolved values: `LimactlPath`, `LimaHome`, `SSHPath` strings via
  `stringOrEnv`; `Timeout`/`StartTimeout` durations from `int64OrEnv`.

  Behavior note (intended, per design): with `LIMA_HOME` set in the
  environment and `lima_home` unset, resources now land under `$LIMA_HOME`
  instead of `~/.lima`. `main.go`'s `HOME/.lima` fallback stays as the last
  resort (it only fires when both attribute and env are empty).

- [ ] **1d. Configure-level tests (provider_configure_test.go, NOT parallel).**

  First add `clearProviderEnv(t)` to every existing Configure test that
  asserts default/empty values (`TestProviderConfigureSuccess` and siblings)
  so ambient env cannot break them. New tests:
  - `TestProviderConfigureEnvFallbacks`: set all five env vars; configure
    with empty attrs; captured `FactoryInput` carries the env values
    (`LimactlPath`, `LimaHome`, `SSHPath`, `Timeout`, `StartTimeout`).
  - `TestProviderConfigureAttributeBeatsEnv`: attr set + env set → attr wins.
  - `TestProviderConfigureInvalidEnvTimeout`: `TF_LIMA_TIMEOUT_SECONDS=abc` →
    error diagnostic, factory NOT called.
  - `TestProviderConfigureNegativeEnvStartTimeout`: `=-5` → error diagnostic.

- [ ] **1e. Docs.**

  `templates/index.md.tmpl`: after the provider attribute table, add a short
  note documenting the env fallbacks (names, precedence attribute > env >
  default, `LIMA_HOME` honored for the local host). Update the `lima_home`
  table row default to `` `$LIMA_HOME`, else `~/.lima` ``. Run `make docs`;
  commit any regenerated `docs/index.md` diff.

- [ ] **1f. ROADMAP.** Move the "Environment-driven provider configuration"
  bullet from **Now** to the top of **Done** (newest-first list).

- [ ] **1g. Gate + commit.** `make lint && make test_unit`, then:
  `git commit` — `feat: environment-driven provider configuration with LIMA_HOME fallback`

---

## Task 2 — Disk grow-only plan modifier

> **Done** — commit `cdf607a`. Deviation: the planned `res.Plan()`
> integration test is impossible — terraform-plugin-framework v1.19.0 has no
> `resource.Plan` (schema plan modifiers run inside the providerserver). The
> direct `PlanModifyString` unit tests plus schema-attachment tests
> (`TestDiskSchemaGrowOnlyModifier`, `TestInstanceSchemaGrowOnlyModifier`)
> replace it.

Block shrinking at plan time on both size attributes: `lima_disk.size`
(`attrSize`, StringAttribute, Required) and `lima_instance.disk`
(`attrDisk`, StringAttribute, Optional). The CLI-side refusal
(`ErrDiskShrink`) stays as backstop. Parse sizes with `helpers.ParseSize`
(already imported by both resource files).

### Files

- New `internal/provider/growonly.go`
- New `internal/provider/growonly_test.go`
- Edit `internal/provider/export_test.go` (export the modifier type)
- Edit `internal/provider/resource_disk.go` (attach to `attrSize`)
- Edit `internal/provider/resource_instance.go` (attach to `attrDisk`)
- Edit `ROADMAP.md`

### Steps

- [ ] **2a. Failing tests (growonly_test.go, package provider_test).**

  Export via `export_test.go`:

  ```go
  func NewGrowOnlySize() planmodifier.String { return growOnlySize{} }
  ```

  Unit tests call `PlanModifyString` directly with hand-built
  `planmodifier.StringRequest{StateValue, PlanValue, Path: path.Root("size")}`
  and a `&planmodifier.StringResponse{}`; assert via `resp.Diagnostics`:
  - `TestGrowOnlySizeShrink`: state `50GiB`, plan `20GiB` → one error
    diagnostic; detail contains both sizes and a recreate remedy.
  - `TestGrowOnlySizeGrow`: `20GiB` → `50GiB` → no diagnostics.
  - `TestGrowOnlySizeEqual`: `50GiB` → `50GiB` → no diagnostics.
  - `TestGrowOnlySizeSkips`: state null (create), plan null (destroy),
    unknown state or plan, malformed size on either side (`"big"`) → no
    diagnostics (apply-time parsers report malformed values).
  - `TestGrowOnlySizeDescription`: `Description`/`MarkdownDescription`
    non-empty, no trailing period (Describer contract).

  Integration test (in `resource_disk_test.go`, using existing disk attrs
  helpers + `stateWith`/`planValue`): build `resource.PlanRequest` with state
  size `50GiB` and config size `20GiB`, call `res.Plan(...)`, expect an error
  diagnostic. Name: `TestDiskPlanShrinkBlocked`.

- [ ] **2b. Implement `growonly.go`.**

  ```go
  package provider

  // growOnlySize blocks shrinking of size attributes at plan time: Lima
  // cannot shrink disks (qemu-img refuses; the service-layer ErrDiskShrink
  // refusal is the backstop). Growth, equality, and unknown/null transitions
  // pass through untouched; malformed sizes are left to apply-time parsers.
  type growOnlySize struct{}

  var _ planmodifier.String = growOnlySize{}

  func (growOnlySize) Description(context.Context) string {
      return "blocks shrinking the size at plan time"
  }

  func (growOnlySize) MarkdownDescription(context.Context) string {
      return "blocks shrinking the size at plan time"
  }

  func (growOnlySize) PlanModifyString(
      _ context.Context, req planmodifier.String, resp *planmodifier.StringResponse,
  ) {
      if req.StateValue.IsNull() || req.PlanValue.IsNull() ||
          req.StateValue.IsUnknown() || req.PlanValue.IsUnknown() {
          return
      }

      oldBytes, oldErr := helpers.ParseSize(req.StateValue.ValueString())
      newBytes, newErr := helpers.ParseSize(req.PlanValue.ValueString())
      if oldErr != nil || newErr != nil {
          return
      }

      if newBytes < oldBytes {
          resp.Diagnostics.AddError(
              "Size Cannot Shrink",
              fmt.Sprintf("size cannot decrease from %s to %s: Lima cannot shrink disks. "+
                  "Recreate the resource with the new size (this destroys existing data), "+
                  "or keep the current size",
                  req.StateValue.ValueString(), req.PlanValue.ValueString()),
          )
      }
  }
  ```

  (Imports: `context`, `fmt`, `planmodifier`, `helpers`, `path` not needed.)

- [ ] **2c. Attach.**

  `resource_disk.go` `attrSize`: add
  `PlanModifiers: []planmodifier.String{growOnlySize{}}`.
  `resource_instance.go` `attrDisk`: same. Both files already import
  `planmodifier` and `helpers` (instance file: check — it imports `domain`
  only today; add `helpers` import there if missing).

- [ ] **2d. ROADMAP.** Move "Disk grow-only plan modifier" from **Now** to
  **Done** (top of list).

- [ ] **2e. Gate + commit.** `make lint && make test_unit`;
  `git commit` — `feat: block disk shrink at plan time (grow-only modifier)`

---

## Task 3 — Degraded-start tolerance

> **Done** — deviating from the sketch below: the fake needed a
> `startDegraded` knob (StartInstance returns the error but marks the
> instance Running), because the fake `StopInstance` flips status to Stopped
> and the post-edit path (stop → edit → restore) cannot otherwise express
> "start failed but VM is running". Three existing error tests updated to
> register/keep a stopped instance (`createStatus` knob for create, inline
> stopped instance for update paths). Warning helper `addDegradedStartWarning`
> is shared by all three call sites.

`limactl start` can exit non-zero while the VM is actually running. When a
start call fails, re-inspect the instance; if its status is `Running`
(case-insensitive, `statusRunning` const), continue with a warning instead of
failing the apply. Covers all three start paths: create (`startIfRunning`),
update (`applyRunning`), post-edit (`restoreRunning`).

### Files

- Edit `internal/provider/resource_instance.go`
- Edit `internal/provider/fakes_test.go` (status knob)
- Edit `internal/provider/resource_instance_test.go`
- Edit `ROADMAP.md`

### Steps

- [ ] **3a. Fake knob (fakes_test.go).** Add field
  `createStatus string` to `fakeInstanceService`; in `CreateInstance`, after
  `inst := baseInstance()`, apply
  `if f.createStatus != "" { inst.Status = f.createStatus }`. Empty default
  keeps existing behavior (`instanceStatus` = "Running").

- [ ] **3b. Failing tests (resource_instance_test.go).**

  - `TestInstanceCreateRunningDegradedStart`: `svc.startErr = errFakeOp`,
    default create status Running, `running = true`. Create → NO error
    diagnostic; exactly one warning whose summary contains "Degraded" and
    detail mentions the instance is running. State still set.
  - `TestInstanceCreateRunningStartError` (UPDATE existing): add
    `svc.createStatus = instanceStatusStopped` so the re-inspection finds a
    stopped instance → error path preserved ("Unable to Start Instance").
  - `TestInstanceCreateRunningStartErrorListFails`: `startErr` set +
    `listErr = errFakeOp` + create status Running → error diagnostic
    (re-inspection failure must not mask the start failure).
  - `TestInstanceUpdatePowerStartDegraded`: update path — state stopped,
    plan running, `startErr` set, registered instance Running → warning, no
    error. (Use existing update-test harness; register the fake instance via
    the service's instances map as other update tests do.)
  - Audit: run the full instance test file; any other test that expects an
    error from a failed start while the fake instance is Running gets
    `createStatus = instanceStatusStopped` (same rationale as 3b-2).

- [ ] **3c. Implement (resource_instance.go).**

  New helper:

  ```go
  // startInstanceWithTolerance starts the VM and tolerates a degraded start:
  // limactl start can exit non-zero while the instance is actually running
  // (e.g. slow guest agent). In that case degraded is true and the caller
  // warns instead of failing; a re-inspection failure keeps the original
  // start error.
  func startInstanceWithTolerance(
      ctx context.Context, svc domain.InstanceService, name string,
  ) (degraded bool, err error) {
      err = svc.StartInstance(ctx, name)
      if err == nil {
          return false, nil
      }

      inst, listErr := svc.ListInstance(ctx, name)
      if listErr == nil && strings.EqualFold(inst.Status, statusRunning) {
          return true, nil
      }

      return false, err
  }
  ```

  Signature changes (all return `(bool, error)`):
  - `startIfRunning` — delegates to the helper; wraps err as today.
  - `applyRunning` — start branch uses the helper; stop branch returns
    `(false, nil)` on success.
  - `restoreRunning` — propagates the helper's `(bool, error)`.

  Call sites emit the warning (summary `"Instance Started in Degraded State"`,
  detail explains limactl reported a degraded start but the instance is
  running and guest features may misbehave; wording to builder):
  - Create (~line 746): after `startIfRunning`, if degraded →
    `resp.Diagnostics.AddWarning(...)`, continue to lifecycle/refresh.
  - Update (~line 906): same after `applyRunning`.
  - `applyEdit` (~line 1008): same after `restoreRunning`.

- [ ] **3d. ROADMAP.** Move "Degraded-start tolerance" from **Now** to
  **Done** (top).

- [ ] **3e. Gate + commit.** `make lint && make test_unit`;
  `git commit` — `feat: tolerate degraded limactl start when instance is running`

---

## Task 4 — Dedicated `ErrSSHTransport` diagnostics

> **Done** — deviating from the sketch: `internal/provider/errors.go` already
> had a sentinel block, so `serviceError` was appended there (new
> `errors_test.go` for the renderer plus resource-level tests:
> `TestInstanceCreateSSHTransportError`, `TestInstanceReadRemoteLimactlNotFound`,
> `TestDiskCreateSSHTransportError`, `TestNetworkCreateSSHTransportError`).
> One extra site converted beyond the plan: snapshot ImportState
> ("Unable to Import Snapshot").

Move the SSH sentinels to `domain` (provider may not import `internal/lima`),
add a central diagnostic renderer, and apply it at every service-error
`AddError` site in resources.

### Files

- Edit `internal/domain/errors.go` (canonical sentinels)
- Edit `internal/lima/errors.go` (aliases)
- Edit `internal/provider/errors.go` (renderer)
- Edit `internal/provider/export_test.go` (export renderer)
- Edit `internal/provider/hostresource.go` (shared Read/Delete helpers)
- Edit `internal/provider/resource_instance.go`, `resource_disk.go`,
  `resource_network.go`, `resource_snapshot.go` (site conversion)
- Edit `internal/provider/resource_instance_test.go`, `resource_disk_test.go`
  (diagnostic tests)
- Edit `ROADMAP.md`

### Steps

- [ ] **4a. Move sentinels.**

  `internal/domain/errors.go` — append to the sentinel var block:

  ```go
  // ErrSSHTransport marks transport-level failures for remote hosts: ssh
  // itself failed (connection, authentication, host-key problems) rather
  // than the remote limactl. Rendered with a dedicated diagnostic.
  ErrSSHTransport = errors.New("ssh transport failure")
  // ErrRemoteLimactlNotFound is returned when limactl cannot be found on a
  // remote host through the probe chain.
  ErrRemoteLimactlNotFound = errors.New("limactl not found on remote host")
  ```

  `internal/lima/errors.go` — replace the two `errors.New` definitions with
  aliases (import `internal/domain`):

  ```go
  // Canonical definitions live in internal/domain so the provider can
  // classify transport failures without importing internal/lima.
  ErrSSHTransport          = domain.ErrSSHTransport
  ErrRemoteLimactlNotFound = domain.ErrRemoteLimactlNotFound
  ```

  Keep `ErrSSHTargetRequired` / `ErrSSHUserTargetConflict` in lima (they are
  constructor-time errors, not service diagnostics). `internal/lima`'s own
  tests keep matching via the aliases (same error values). Run
  `go test ./internal/lima/...` to confirm nothing breaks.

- [ ] **4b. Renderer (provider/errors.go).**

  ```go
  // serviceError renders a service error for a diagnostic: SSH transport
  // failures and missing remote limactl get dedicated summaries with
  // actionable remedies; everything else keeps the caller's summary and the
  // raw error text.
  func serviceError(err error, summary string) (string, string) {
      switch {
      case errors.Is(err, domain.ErrSSHTransport):
          return "SSH Transport Error", err.Error() +
              ". Check the host's SSH connectivity and configuration " +
              "(reachability, key-based auth, host keys); the provider " +
              "could not run limactl over SSH on the host"
      case errors.Is(err, domain.ErrRemoteLimactlNotFound):
          return "Remote limactl Not Found", err.Error() +
              ". Install limactl on the remote host (>= 2.2.1) or set " +
              "limactl_path for the host"
      default:
          return summary, err.Error()
      }
  }
  ```

  Export for tests via `export_test.go`:
  `func ServiceError(err error, summary string) (string, string) { return serviceError(err, summary) }`

- [ ] **4c. Apply at sites.**

  Shared helpers (`hostresource.go`):
  - `listHostResource` line ~66 and `deleteHostResource` line ~89: replace
    `diags.AddError(summary, err.Error())` with
    `sum, detail := serviceError(err, summary); diags.AddError(sum, detail)`.
    (These cover instance/disk/network Read+Delete.)

  Resource sites (each `AddError(<summary>, err.Error())` where err came from
  a service call):
  - `resource_instance.go`: create (741), start (748), protection (888),
    autostart (895), power state (908), stop-for-edit (996), edit (1003),
    post-edit power (1010).
  - `resource_disk.go`: create (125), resize (214).
  - `resource_network.go`: create (115).
  - `resource_snapshot.go`: create (114), read-after-create (122), read
    (172), delete (~260 — keep the `ErrSnapshotNotFound` early-return branch,
    render only the fall-through).

  NOT converted (keep raw): config-decode errors, "Provider Not Configured",
  import-ID parse errors, "Invalid Host" (has its own remedy), and data
  sources (design scope: resources only).

- [ ] **4d. Tests.**

  - `provider/errors_test.go` (new, or extend an existing file): direct
    `ServiceError` unit tests — SSH error → ("SSH Transport Error", detail
    with remedy fragment); remote-limactl error → dedicated summary; generic
    error → passthrough summary + raw text.
  - Resource-level (fakes inject wrapped sentinels):
    `svc.startErr = fmt.Errorf("ssh: exit 255: %w", domain.ErrSSHTransport)`
    on instance Create with `running = true` → diagnostic summary is exactly
    "SSH Transport Error". Same pattern for disk Create
    (`createErr`) and network Create. Name them
    `TestInstanceCreateSSHTransportError`, `TestDiskCreateSSHTransportError`,
    `TestNetworkCreateSSHTransportError`.
  - Read path: fake `listErr` wrapped with `domain.ErrRemoteLimactlNotFound`
    → `TestInstanceReadRemoteLimactlNotFound` asserts the dedicated summary.

- [ ] **4e. ROADMAP.** Move "Dedicated `ErrSSHTransport` diagnostics" from
  **Now** to **Done** (top).

- [ ] **4f. Gate + commit.** `make lint && make test_unit`;
  `git commit` — `feat: dedicated diagnostics for SSH transport failures`

---

## Task 5 — Examples validation in CI

> **Done** — deviating from the sketch: `tofu init -backend=false` was
> dropped. With `dev_overrides` set, init still queries the registry for
> `motim/lima` (not published) and fails — tofu's own warning says to skip
> init in dev-override mode. `tofu validate` resolves the provider schema
> from the dev override without init. Verified locally (OpenTofu v1.13.11,
> clean copies of all 8 example dirs): `fmt -check` + `validate` all pass.

New `examples` job in `.github/workflows/ci.yaml` (ubuntu, every push/PR):
build the provider, point tofu at it via `dev_overrides` (the same mechanism
used to validate examples locally), then `fmt -check` + `init -backend=false`
+ `validate` every example dir. Schema-only validation — no Lima needed.

### Files

- Edit `.github/workflows/ci.yaml`
- Possibly edit `examples/*/main.tf` (formatting only, if `fmt -check` fails)
- Edit `ROADMAP.md`

### Steps

- [ ] **5a. Reproduce locally first.** Run the exact commands the job will
  run (build + dev-overrides rc + loop over `examples/*/` with
  `tofu -chdir=... fmt -check`, `init -backend=false`, `validate`). If any
  example fails `fmt -check`, run `tofu fmt` on it and include the formatting
  fix in this task's commit.

- [ ] **5b. Add the job** (after the `unit` job; keep `acc` last):

  ```yaml
    examples:
      name: Examples validation
      runs-on: ubuntu-latest
      timeout-minutes: 15
      steps:
        - uses: actions/checkout@v5
        - uses: actions/setup-go@v6
          with:
            go-version-file: go.mod
        - uses: opentofu/setup-opentofu@v1
          with:
            tofu_wrapper: false
        - name: Build provider
          run: make build
        - name: Configure dev overrides
          run: |
            cat > "$RUNNER_TEMP/terraform.rc" <<EOF
            provider_installation {
              dev_overrides {
                "motim/lima" = "${GITHUB_WORKSPACE}/bin"
              }
              direct {}
            }
            EOF
            echo "TF_CLI_CONFIG_FILE=$RUNNER_TEMP/terraform.rc" >> "$GITHUB_ENV"
        - name: Validate examples
          run: |
            for dir in examples/*/; do
              echo "::group::$dir"
              tofu -chdir="$dir" fmt -check
              tofu -chdir="$dir" init -backend=false
              tofu -chdir="$dir" validate
              echo "::endgroup::"
            done
  ```

  Notes: `opentofu/setup-opentofu@v1` verified to exist (v1.0.8); examples
  use `source = "motim/lima"` which matches the dev-overrides key exactly;
  `tofu_wrapper: false` keeps plain tofu semantics.

- [ ] **5c. ROADMAP.** Move "Examples validation in CI" from **Now** to
  **Done** (top).

- [ ] **5d. Gate + commit.** `make lint` (workflow yaml isn't linted by Go
  tooling, but keep the gate green);
  `git commit` — `ci: validate examples on every push (fmt + tofu validate)`

---

## Task 6 — Final gates and wrap-up

- [ ] **6a. Full gates:** `make lint`, `make test_unit`, `make test_acc`,
  `make docs-check`. All green required.
- [ ] **6b. Coverage:** `go tool cover -func=.coverage.out | tail -1` —
  combined coverage must remain 100% (AGENTS.md target). If the new code
  (envconfig, growonly, serviceError, startInstanceWithTolerance) has
  uncovered branches, add tests until 100%.
- [ ] **6c. ROADMAP consistency:** the **Now** section must be empty except
  possibly a note; all five items appear in **Done**; no dangling references.
  If **Now** becomes empty, state the next target explicitly (first **Next**
  item) so the file still reads as a roadmap.
- [ ] **6d.** Commit any residual diffs (docs regen, coverage tests):
  `chore: roadmap Now batch wrap-up` — or fold into 6a–6c fixes.

## Out of scope (explicit)

- Any **Next**/**Later** roadmap item (in-place edits, partial create
  recovery, template discovery, Linux support, etc.).
- Env configuration for the `hosts` map or per-host attributes.
- Data-source SSH diagnostics (resources only, per design).
- Terraform (vs OpenTofu) validation in CI — Later item (compat matrix).
- The README/templates "Lima itself only runs on macOS" wording — tied to the
  Later Linux item.