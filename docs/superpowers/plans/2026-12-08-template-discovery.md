# Template discovery and pinning — implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a `lima_templates` data source (catalogue + moving-target classification + filters, remote-host aware) and plan-time validation of the instance `template` attribute (missing → error, moving target → warning with pinned siblings).

**Architecture:** Provider-local changes only — no domain changes (`HostInfo.Templates []TemplateInfo` and `HostService.Info` already exist). One shared classification helper (`templates.go`) feeds both the data source column and the `ModifyPlan` warning. `ModifyPlan` follows the snapshot precedent (best-effort, silent skips) but uses `ForHost` + silent skip, never `resolveHostServices` (which adds an "Invalid Host" error).

**Tech Stack:** Go, terraform-plugin-framework v1.19.0, existing provider fakes.

**Spec:** `docs/superpowers/specs/2026-12-08-template-discovery-design.md` (commit `9e63e42`; builder check: Sound with fixes, all incorporated)

## Global Constraints

- Provider imports only `internal/domain`; NO domain changes (no new types, no interface changes).
- No `//nolint:`; `.golangci.yaml` untouched; `make lint` green (cyclop ≤10, funlen ≤60, gocognit ≤30, exhaustruct on EVERY struct literal incl. tests, wsl_v5, lll 120, goconst 3+, noinlineerr, varnamelen, err113, testpackage → unexported helpers need `export_test.go` wrappers).
- 100% unit coverage on new code; every new branch needs a test.
- `examples/` must pass `tofu fmt -check` + `tofu validate` (CI runs both over `examples/*/`); house style: Portuguese comments.
- Conventional commits, one per task; ROADMAP Next → Done in the final task.
- Work on `master` (established workflow for this thread).

## Review Focus

Input classes the spec implies but no single task test names outright — each pinned to the task that owns the code:

1. **Unknown host at plan time** (`host = var.unknown`): `hostFromModel` coerces unknown to `"local"` — validation MUST skip instead of checking the local catalogue (would produce false plan-blocking errors). → Task 2, `TestInstanceModifyPlanUnknownHost`.
2. **Removed/unknown host at plan time**: `ForHost` fails — silent skip, NO "Invalid Host" error diagnostic (best-effort check must not hard-fail the plan). → Task 2, `TestInstanceModifyPlanRemovedHost`.
3. **`template:X.yaml`** (resolves at apply — `templatestore.Read` keeps non-digit extensions — but the catalogue lists `ubuntu`, not `ubuntu.yaml`): normalization must prevent a false "Template Not Found" error. → Task 2, `TestInstanceModifyPlanYAMLSuffix`.
4. **`include_internal` left null**: data-source bool attributes have no schema default — null MUST behave as false. → Task 1, `TestTemplatesDataSourceIncludeInternal`.
5. **Internal names never count as sibling evidence**: catalogue `{ubuntu, _images/ubuntu-24.04}` (no public `ubuntu-24.04`) → `ubuntu` is NOT a moving target, even with `include_internal=true`. → Task 1, `TestMovingTargetNames` (internal-sibling case) + `TestTemplatesDataSourceIncludeInternal` (flag assertion).

## Context for the implementer

- Data source pattern: `internal/provider/data_source_disks.go` (config model mirrors the full schema 1:1 — `Config.Get` hard-fails on mismatch; output model + `total_count` + host echo).
- `ModifyPlan` precedent: `internal/provider/resource_snapshot.go:311` (`resp.Plan = req.Plan` first; silent skips). Test helper `modifyPlan` lives in `resource_snapshot_test.go` (same `provider_test` package) — reuse it.
- Test helpers: `newFakeHostService(info)`, `baseHostInfo()`, `newHostClient(svc)`, `newHostClientWithRemote(local, remote, name)`, `configureDataSource`, `dataSourceReadRequest`, `emptyDataSourceResponse`, `tfsdkPlan`, `stateWith`, `nullState`, `instanceAttrs`, `configureResource`, `instanceName`, `variantUbuntu` ("ubuntu"), `hostNameCI` ("ci").
- `newInstanceClient` wires `Host: nil` — Task 2 adds `newInstanceClientWithHost` (fakes_test.go) and ModifyPlan must skip when `services.Host == nil`.
- `templateExists` (`internal/lima/config-router.go:645`): `os.Stat` + `IsRegular() || IsDir()` — mirror for local-path checks (NOT `IsRegular()` only).
- `templatestore.Read` extension rule (mirror for the existence-check skip): `filepath.Ext(name)`; skip the catalogue check when the extension has length ≥ 2 and `!unicode.IsDigit(rune(ext[1]))` (e.g. `.sh`); digit-extensions like `.04` in `ubuntu-24.04` do NOT skip.
- `TestDataSourceMetadataAndSchema` (`data_sources_test.go:18`) indexes data sources 0–4 — the new one registers LAST (index 5) and the test gains a case.
- `export_test.go` pattern: `package provider` wrappers for unexported symbols.
- Lint traps: `exhaustruct` on every struct literal; `noinlineerr` forbids `if err := ...; err != nil`; `varnamelen` (no `n`, `c`); cyclop forces splitting the ModifyPlan skip chain into helpers (the plan pins the split).

## Verified ground facts (do not re-derive)

- Catalogue source of truth: `limactl info` templates come from `templatestore.Templates()`, same search paths (LIMA_HOME + share dirs) as resolution — user-added templates appear. Lima 2.3.1 verified.
- `template:https://...` does NOT resolve via `template copy --fill` on 2.3.1, but the check skips `://` refs anyway (future-proof; apply surfaces failures).
- The framework runs resource `ModifyPlan` after plan modifiers and regardless of RequiresReplace — template changes DO reach it.
- Data-source schema attributes have no `Default` field (resource attributes do) — `include_internal` default is null→false inside `Read`.
- Real 2.3.1 catalogue: the versioned-sibling rule flags exactly ubuntu, debian, alpine, almalinux, rocky, fedora, centos-stream, opensuse-leap, oraclelinux, freebsd, macos, windows (+ `experimental/almalinux-kitten`). Known misses (accepted): archlinux, ubuntu-lts, opensuse.

## Task order

1. Task 1 — Classification helper + `lima_templates` data source (+ docs regen).
2. Task 2 — Plan-time template validation (instance `ModifyPlan`).
3. Task 3 — Examples + ROADMAP + final gates.

---

### Task 1: Classification helper + `lima_templates` data source

**Files:**
- Create: `internal/provider/templates.go` (classification helpers)
- Create: `internal/provider/data_source_templates.go` (data source)
- Create: `internal/provider/data_source_templates_test.go` (tests)
- Modify: `internal/provider/constants.go` (new attr constants)
- Modify: `internal/provider/provider.go` (`DataSources()` registration — LAST, index 5)
- Modify: `internal/provider/export_test.go` (export wrappers)
- Modify: `internal/provider/data_sources_test.go` (`TestDataSourceMetadataAndSchema` new case)
- Regenerate: `docs/` via `make docs`

**Interfaces:**
- Consumes: `domain.TemplateInfo{Name, Location}`, `domain.HostInfo.Templates`, `HostService.Info`, `Client.ForHost`, `hostFromModel`, `unknownHostRemedy`, `hostQueryDescription`, existing constants `attrHost`/`attrTemplates`/`attrName`/`attrLocation`/`attrTotalCount`.
- Produces (Task 2 consumes): `movingTargetNames(catalogue []domain.TemplateInfo) map[string]bool`; `versionedSiblings(name string, catalogue []domain.TemplateInfo) []string`; test wrappers `MovingTargetNames` / `VersionedSiblings` in `export_test.go`.

- [ ] **Step 1: Write the failing classification tests**

  a. Add to `constants.go` (keep the block gofmt-aligned): `attrNamePrefix = "name_prefix"`, `attrIncludeInternal = "include_internal"`, `attrMovingTarget = "moving_target"`.

  b. Add wrappers to `export_test.go` (package provider): `func MovingTargetNames(c []domain.TemplateInfo) map[string]bool { return movingTargetNames(c) }` and `func VersionedSiblings(name string, c []domain.TemplateInfo) []string { return versionedSiblings(name, c) }`.

  c. New `internal/provider/data_source_templates_test.go` — `TestMovingTargetNames` table (each case: catalogue → expected set):
  - `{ubuntu, ubuntu-24.04}` → `{ubuntu: true}` (versioned names never flagged themselves)
  - `{docker}` → `{}` (bare without siblings)
  - `{ubuntu, _images/ubuntu-24.04}` → `{}` (internal sibling does NOT count — Review Focus 5)
  - `{experimental/almalinux-kitten, experimental/almalinux-kitten-10}` → `{experimental/almalinux-kitten: true}` (`/`-names, greedy match across `/`)
  - `{centos-stream, centos-stream-9, centos-stream-10}` → `{centos-stream: true}`
  - `{_images/ubuntu, _default/mounts}` → `{}` (internal names never flagged)

  d. `TestVersionedSiblings`: catalogue `{ubuntu, ubuntu-24.04, ubuntu-22.04, _images/ubuntu-20.04}` → `versionedSiblings("ubuntu", ...)` = `["ubuntu-24.04", "ubuntu-22.04"]` (catalogue order, internal excluded); `versionedSiblings("docker", ...)` = empty.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/provider/... -run "TestMovingTargetNames|TestVersionedSiblings" -count=1`
Expected: build FAIL (undefined: movingTargetNames / wrappers).

- [ ] **Step 3: Implement `templates.go`**

```go
// movingTargetNames returns the set of public catalogue names that are
// moving targets: bare names with a public versioned sibling
// (X + X-<digits/dots>). Internal (`_`-prefixed) names are never flagged
// and never count as sibling evidence.
func movingTargetNames(catalogue []domain.TemplateInfo) map[string]bool
```

Approach: build the public-name set; for each public name matching `^(.+)-[\d.]+$` (package-level `regexp.MustCompile`), if its base is public, mark the base. `versionedSiblings(name, catalogue)` returns public names whose versioned base equals `name`, in catalogue order.

- [ ] **Step 4: Run classification tests to verify they pass**

Run: `go test ./internal/provider/... -run "TestMovingTargetNames|TestVersionedSiblings" -count=1`
Expected: PASS.

- [ ] **Step 5: Write the failing data source tests**

All in `data_source_templates_test.go` (pattern: `newFakeHostService` + `prov.DataSources(ctx)[5]()` + `configureDataSource` + `dataSourceReadRequest` + `emptyDataSourceResponse`; read state into a test model — the output model is unexported, so either add an `export_test.go` wrapper type or decode into an anonymous struct matching the schema; prefer the existing `hostOutputModelForTest`-style approach used in `data_sources_test.go`):

- `TestTemplatesDataSourceRead`: catalogue `{ubuntu, ubuntu-24.04, _images/ubuntu-20.04, docker}` → state has 2 public templates (ubuntu with `moving_target=true`, docker false), `total_count=2`, host echoed.
- `TestTemplatesDataSourceNamePrefix`: `name_prefix="ubuntu"` → only ubuntu rows.
- `TestTemplatesDataSourceIncludeInternal`: null → internal hidden (Review Focus 4); `true` → internal shown; assert `ubuntu` `moving_target=false` when the ONLY sibling is internal (Review Focus 5).
- `TestTemplatesDataSourceReadError`: `infoErr = errFakeOp` → error diagnostic.
- `TestTemplatesDataSourceReadNoService`: nil client → "Provider Not Configured".
- `TestTemplatesDataSourceInvalidHost`: `host="nope"` → "Invalid Host".
- `TestTemplatesDataSourceRemoteHost`: `newHostClientWithRemote` → remote catalogue returned.

  Update `TestDataSourceMetadataAndSchema`: add case `{5, "lima_templates", []string{attrHost, attrNamePrefix, attrIncludeInternal, attrTemplates, attrTotalCount}}`.

- [ ] **Step 6: Run tests to verify they fail**

Run: `go test ./internal/provider/... -run "TestTemplatesDataSource|TestDataSourceMetadataAndSchema" -count=1`
Expected: FAIL (index 5 undefined / type missing).

- [ ] **Step 7: Implement `data_source_templates.go` + register**

- Models: `templateOutputModel{Name, Location string; MovingTarget bool}` (tfsdk `name`/`location`/`moving_target`); `templatesModel{Templates []templateOutputModel; Count int; Host types.String}`; `templatesConfigModel` mirroring the FULL schema 1:1 (`NamePrefix types.String`, `IncludeInternal types.Bool`, `Templates types.List`, `Count types.Int64`, `Host types.String` — exhaustruct applies).
- Schema: `attrHost` Optional (`hostQueryDescription`); `attrNamePrefix` Optional string ("Only include templates whose name starts with this prefix."); `attrIncludeInternal` Optional bool (Description states the default: "Include Lima's internal templates (names starting with `_`). Defaults to false."); `attrTemplates` Computed ListNested (nested `attrName`/`attrLocation`/`attrMovingTarget`, all Computed); `attrTotalCount` Computed Int64. MarkdownDescription: "Returns the Lima template catalogue with moving-target classification."
- Read: nil client → "Provider Not Configured"; `Config.Get`; `ForHost(hostFromModel(cfg.Host))` → "Invalid Host" + `unknownHostRemedy(err, false)`; `services.Host.Info(ctx)` → error → "Unable to List Templates"; `includeInternal := !cfg.IncludeInternal.IsNull() && cfg.IncludeInternal.ValueBool()`; classify over the FULL catalogue BEFORE filtering; filter: internal (`strings.HasPrefix(name, "_")`) hidden unless includeInternal, then `name_prefix` prefix match; set state (Count = len(filtered), Host echoed).
- Register LAST in `provider.go` `DataSources()`.

- [ ] **Step 8: Run data source tests to verify they pass**

Run: `go test ./internal/provider/... -run "TestTemplatesDataSource|TestDataSourceMetadataAndSchema" -count=1`
Expected: PASS.

- [ ] **Step 9: Docs regen + gates + commit**

```
make docs        # new docs/data-sources/templates.md (tfplugindocs download is flaky — retry on chmod error)
make lint
make test_unit
git add -A && git commit -m "feat: add lima_templates data source with moving-target classification"
```

---

### Task 2: Plan-time template validation (instance `ModifyPlan`)

**Files:**
- Modify: `internal/provider/resource_instance.go` (`ModifyPlan` + helpers; place next to the other plan/recovery helpers)
- Modify: `internal/provider/fakes_test.go` (`newInstanceClientWithHost`)
- Test: `internal/provider/resource_instance_test.go`

**Interfaces:**
- Consumes (Task 1): `movingTargetNames`, `versionedSiblings`; `domain.TemplateInfo`; `hostFromModel`; `template:` prefix convention (`internal/lima/config-router.go:585`).
- Produces: `(*instanceResource).ModifyPlan` (satisfies `resource.ResourceWithModifyPlan`).

- [ ] **Step 1: Write the failing tests**

All use the existing `modifyPlan(t, res, planAttrs, stateAttrs)` helper (resource_snapshot_test.go) with `instanceAttrs(...)`. Client: new `newInstanceClientWithHost(instSvc, hostSvc)` in fakes_test.go (Local HostServices with both wired; remotes empty). Catalogue fixture: `baseHostInfo()` + Templates `{ubuntu, ubuntu-24.04, docker}`.

- `TestInstanceModifyPlanTemplateMissing`: plan `template="template:nonexistent"` → error diagnostic, summary "Template Not Found".
- `TestInstanceModifyPlanTemplateMovingTarget`: plan `template="template:ubuntu"` → WARNING (summary "Template Is a Moving Target") whose detail lists `ubuntu-24.04`; no error.
- `TestInstanceModifyPlanTemplateValid`: plan `template="template:ubuntu-24.04"` → no diagnostics.
- `TestInstanceModifyPlanLocalTemplateMissing`: plan `template="./nope.yaml"` → error "Template File Not Found".
- `TestInstanceModifyPlanLocalTemplateExists`: `t.TempDir()` file → no diagnostics.
- `TestInstanceModifyPlanURLSkip`: `template:https://example.com/x.yaml` → no diagnostics.
- `TestInstanceModifyPlanExtensionSkip`: `template:foo.sh` → no diagnostics.
- `TestInstanceModifyPlanYAMLSuffix`: catalogue has `docker` (not a moving target); plan `template="template:docker.yaml"` → no diagnostics (normalization: `docker.yaml` → `docker`; no false "Template Not Found").
- `TestInstanceModifyPlanNullTemplate`: no template attr (images-only) → no diagnostics.
- `TestInstanceModifyPlanUnknownTemplate`: `template` unknown → no diagnostics (use `instanceAttrs` with a `types.Unknown`-producing value — check how existing tests build unknown attrs; if the helper can't, construct the plan value directly).
- `TestInstanceModifyPlanNilClient`: resource without client → no diagnostics, no panic.
- `TestInstanceModifyPlanUnknownHost`: plan `host` unknown + `template="template:nonexistent"` → NO diagnostics (Review Focus 1 — must NOT validate against local).
- `TestInstanceModifyPlanRemovedHost`: plan `host="nope"` + missing template → NO diagnostics (Review Focus 2 — silent skip).
- `TestInstanceModifyPlanUnchangedTemplate`: state `template="template:ubuntu"`, plan same → no warning (skip; no re-warning on unrelated diffs).
- `TestInstanceModifyPlanTemplateChanged`: state `template="template:docker"`, plan `template="template:ubuntu"` → warning (re-validation on change).
- `TestInstanceModifyPlanInfoFails`: `infoErr` → no diagnostics.
- `TestInstanceModifyPlanNilHostService`: `newInstanceClient` (Host nil) + missing template → no diagnostics, no panic.
- `TestInstanceModifyPlanDestroy`: null plan → no diagnostics. The `modifyPlan` helper always builds a non-null plan from attrs, so build the request inline: `res.(resource.ResourceWithModifyPlan).ModifyPlan(ctx, resource.ModifyPlanRequest{Plan: nullState(t, res)}, &resource.ModifyPlanResponse{Plan: nullState(t, res)})`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/provider/... -run "TestInstanceModifyPlan" -count=1`
Expected: build FAIL (instanceResource does not implement ResourceWithModifyPlan → the helper's type assertion fails) — or diagnostics missing.

- [ ] **Step 3: Implement `ModifyPlan` + helpers (cyclop-safe split)**

```go
// ModifyPlan validates the planned template at plan time: a missing template
// is an error (fail fast before any apply), a moving target is a warning
// listing pinned siblings. Best-effort like the snapshot check: every
// unreadable input silently skips validation.
func (r *instanceResource) ModifyPlan(
    ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse,
)
```

Body (pinned split — keeps cyclop ≤10 / funlen ≤60):
1. `resp.Plan = req.Plan`; skip if `req.Plan.Raw.IsNull()` or `r.client == nil`.
2. `req.Plan.Get` into `InstanceModel`; append diags; skip on error.
3. `ref, ok := templateToValidate(ctx, req, &plan, &resp.Diagnostics)` — skip if !ok. This helper: template null/unknown → false; `plan.Host.IsUnknown()` → false (Review Focus 1 — do NOT let it coerce to local); when state is non-null, `req.State.Get` into a state model, append diags, and skip when state diags errored OR `plan.Template.Equal(state.Template)` (unchanged → skip; create has null state → validates).
4. `services, err := r.client.ForHost(hostFromModel(plan.Host))`; skip on err (silent — Review Focus 2) or `services.Host == nil`.
5. `info, err := services.Host.Info(ctx)`; skip on err.
6. `validateTemplateRef(ref, info.Templates, &resp.Diagnostics)`.

```go
// validateTemplateRef checks one template reference against the catalogue.
func validateTemplateRef(ref string, catalogue []domain.TemplateInfo, diags *diag.Diagnostics)
```

Body: no `template:` prefix → `validateLocalTemplatePath(ref, diags)` (mirror `templateExists`: `os.Stat`, `IsRegular() || IsDir()`; missing → error "Template File Not Found"). With prefix: strip it; skip when the name contains `://` or `filepath.Ext(name)` has length ≥ 2 and `!unicode.IsDigit(rune(ext[1]))`; else check catalogue membership of the name AND of `strings.TrimSuffix(name, ".yaml")` (exhaustruct-free; build the name set once) — missing from both → error "Template Not Found" (detail names the reference + remedy: list templates with the `lima_templates` data source); present → if `movingTargetNames(catalogue)[checkedName]`, warning "Template Is a Moving Target" (detail names the reference + `strings.Join(versionedSiblings(...), ", ")` + the pinning suggestion). `checkedName` is the normalized one that matched.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/provider/... -run "TestInstanceModifyPlan" -count=1`
Expected: PASS.

- [ ] **Step 5: Coverage + gates + commit**

Verify 100% coverage on the new functions (`go tool cover -func` after `go test ./internal/provider/... -coverprofile=.coverage.out`), then:

```
make lint
make test_unit
git add -A && git commit -m "feat: validate instance template at plan time"
```

---

### Task 3: Examples + ROADMAP + final gates

- [ ] **Step 1: Example**

Append to `examples/data-sources/main.tf` (Portuguese comments, house style; must be `tofu fmt`-clean):

```hcl
# Catálogo de templates com classificação de moving targets.
# Templates "pelados" como ubuntu mudam com o tempo; os versionados
# (ubuntu-24.04) são pinados.
data "lima_templates" "available" {
  name_prefix = "ubuntu"
}

output "ubuntu_templates" {
  value = data.lima_templates.available.templates
}
```

Verify: `tofu fmt -check examples/data-sources/ && tofu validate examples/data-sources/` (or `cd examples/data-sources && tofu init -backend=false && tofu validate`).

- [ ] **Step 2: ROADMAP**

Move the "**Template discovery and pinning**" bullet from **Next** to **Done** (newest first, formatting matching prior items): `lima_templates` data source (catalogue + moving-target classification via versioned-sibling heuristic + `name_prefix`/`include_internal` filters, remote-host aware) and plan-time template validation (missing → error with `lima_templates` remedy, moving target → warning listing pinned siblings, local path → existence error; best-effort skips). Note: known heuristic misses (archlinux, ubuntu-lts, opensuse) documented in the design.

- [ ] **Step 3: Final gates**

```
make lint
make test_unit
make test_acc
make docs-check
```

`make test_acc` must pass (no acceptance test added — data sources are unit-tested with fakes per repo convention; ModifyPlan validation is hermetic with fakes). `make docs-check` must pass after Task 1's `make docs` (retry once on the flaky tfplugindocs terraform-binary download error).

- [ ] **Step 4: Commit**

```
git add -A && git commit -m "docs: mark template discovery and pinning done"
```

---

## Left to the builder (pinned behaviour, free choice of shape)

- Exact diagnostic wording beyond the pinned summaries ("Template Not Found", "Template Is a Moving Target", "Template File Not Found", "Unable to List Templates") and required detail content (reference, remedy, sibling list).
- Where the ModifyPlan helpers live (`resource_instance.go` vs a helper file) — keep `applyEdit`-area helpers together if in `resource_instance.go`.
- Test model decoding for the data source state (export wrapper vs anonymous struct) — match `data_sources_test.go` conventions.
- Whether `validateTemplateRef`/`validateLocalTemplatePath` live in `templates.go` or `resource_instance.go`.

## Out of scope (explicit)

- Curated marketplace / template registry (ROADMAP: Later).
- Resolving templates in the data source (cost).
- The broader plan-time validators item (name shape, size/YAML parsing, port ranges) and the cross-attribute validation suite — separate ROADMAP items.
- Auto-pinning (provider never mutates user config).
- Domain changes of any kind.