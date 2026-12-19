# Next Validators Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the two remaining ROADMAP "Next" validations — a plan-time instance-name shape validator and a cross-attribute validation suite — so misconfigurations surface at `terraform validate`/`plan` instead of mid-apply.

**Architecture:** All new checks are pure, host-independent config-level validations added to the existing `instanceResource.ValidateConfig` (the hook `terraform validate` runs), except the socket-path budget, which needs the resolved `LIMA_HOME` and the prefixed real name and therefore runs in `ModifyPlan`. The socket-path formula is extracted to `internal/helpers` as the single source of truth so `internal/lima` and the provider cannot drift.

**Tech Stack:** Go, terraform-plugin-framework (`ValidateConfig`/`ModifyPlan`), existing `internal/provider` validation helpers.

**Spec:** `docs/superpowers/specs/2026-12-10-next-validators-design.md`

## Global Constraints

- Mirror Lima's rules exactly; never stricter or looser. Name rules come from Lima `pkg/identifiers` + `pkg/limatype/dirnames`: regex `^[A-Za-z0-9]+([._-][A-Za-z0-9]+)*$`, **max length 76**, non-empty, and no trailing `.yml`/`.yaml` (case-insensitive).
- Warnings never fail the plan (best-effort), matching the existing autostart-user / host-capability warnings.
- Unknown/null values skip the check (cannot be validated yet) — never error on unknown.
- No `//nolint:` directives; do not edit `.golangci.yaml`. 100% unit coverage. Worktree workflow; Conventional Commits (`type(scope): description`, English).
- The provider depends only on `domain` interfaces and `internal/helpers` — never `internal/lima`.

## Review Focus

Input classes the spec implies that are easy to get wrong; each is pinned by a test in the owning task:

1. **Unknown/null `name`, `mounts`, `port_forwards`, `plain`** — a derived or not-yet-known value must skip the check, not error (Task 1, Task 2, Task 3).
2. **Empty vs valid lists** — `mounts = []` / `port_forwards = []` must not error; only actual duplicates do (Task 2).
3. **`name_prefix` interaction** — the shape check runs on the logical name; the prefixed real name's length budget is the socket-path task's job, not the shape task's (Task 1 vs Task 4).
4. **Remote hosts** — the shape and cross-attribute checks are host-independent and must not require host resolution (Task 1–3); only the socket-path budget reads `LIMA_HOME` (Task 4).
5. **Plain-mode with mounts present but `plain` unknown** — must warn only when `plain` is known-true (Task 3).

---

### Task 1: Name shape validator

**Files:**
- Modify: `internal/provider/resource_instance_validate.go` (add `validateNameShape`, call it from `ValidateConfig`)
- Modify: `internal/provider/constants.go` (add the name regex + max-length constants)
- Test: `internal/provider/resource_instance_validate_test.go`

**Interfaces:**
- Consumes: existing `ValidateConfig(model *InstanceModel, diags *diag.Diagnostics)` wiring; `summaryInvalidInstanceConfig` (constants.go); `knownNonEmptyString` helper.
- Produces: `validateNameShape(model *InstanceModel, diags *diag.Diagnostics)`; constants `instanceNameMaxLen = 76` and `instanceNameRe` (compiled `^[A-Za-z0-9]+([._-][A-Za-z0-9]+)*$`).

- [ ] **Step 1: Write the failing test**

Add `TestInstanceValidateConfigNameShape` to `resource_instance_validate_test.go`. Table-driven over the logical `name`, asserting via `assertInstanceValidateConfig`:
- valid: `"ubuntu"`, `"ubuntu-24.04"`, `"a"`, `"my_instance.name-1"` → no diagnostics.
- invalid (error on path `name`): `""` (empty), `"UPPER ok"` (space), `"foo--bar"` (adjacent separators), `"-lead"` (leading separator), `"trail-"` (trailing separator), `"foo/bar"` (slash), `"name.yml"` and `"NAME.YAML"` (suffix), a 77-char name (over limit), a 76-char name (at limit → valid).
- skip: unknown `name` and null `name` → no diagnostics (use `assertValidateConfigSkips`).

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/provider/ -run TestInstanceValidateConfigNameShape`
Expected: FAIL (validateNameShape not defined / no diagnostics produced).

- [ ] **Step 3: Implement `validateNameShape`**

In `constants.go` add `instanceNameMaxLen = 76` and `var instanceNameRe = regexp.MustCompile(...)`. In `resource_instance_validate.go` add `validateNameShape(model *InstanceModel, diags *diag.Diagnostics)`: skip when `model.Name` is null/unknown; trim; error when empty, when `len(trimmed) > instanceNameMaxLen`, when `!instanceNameRe.MatchString(trimmed)`, or when the lowercased trimmed value ends in `.yml`/`.yaml`. Use `summaryInvalidInstanceConfig` and `diags.AddAttributeError(path.Root(attrName), ...)` with a detail naming the specific violation. Call it from `ValidateConfig` alongside the existing three checks.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/provider/ -run TestInstanceValidateConfigNameShape`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/provider/resource_instance_validate.go internal/provider/constants.go internal/provider/resource_instance_validate_test.go
git commit -m "feat(provider): validate instance name shape at plan time"
```

---

### Task 2: Duplicate mount locations and duplicate port forwards

**Files:**
- Modify: `internal/provider/resource_instance_validate.go` (add `validateDuplicateMounts`, `validateDuplicatePortForwards`, call both from `ValidateConfig`)
- Test: `internal/provider/resource_instance_validate_test.go`

**Interfaces:**
- Consumes: `MountsFromList(list types.List) ([]domain.MountShape, error)` and `PortForwardsFromList(list types.List) ([]domain.PortForwardShape, error)` (model_decode.go) to decode the model lists; `mountIdentity(domain.MountShape) string` and `portForwardIdentity(domain.PortForwardShape) string` (listedit.go) for the identity key.
- Produces: `validateDuplicateMounts(model *InstanceModel, diags *diag.Diagnostics)`, `validateDuplicatePortForwards(model *InstanceModel, diags *diag.Diagnostics)`.

- [ ] **Step 1: Write the failing tests**

Add `TestInstanceValidateConfigDuplicateMounts` and `TestInstanceValidateConfigDuplicatePortForwards`:
- Duplicate mounts: two entries with the same normalized `location` (e.g. both `"/data"` and `"~/data"` after normalization, or two identical `"/data"`) → error on the second entry's path; distinct locations → no diagnostics; empty/unknown/null list → skip.
- Duplicate port forwards: two entries with the same identity (same `guestSocket`, or same `guestPort`) → error on the second; differing `guestPort`/`guestSocket` → no diagnostics; empty/unknown/null → skip.
Reuse the element-decoding pattern from `validateNetworksExclusivity` (skip non-object/null/unknown elements).

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/provider/ -run 'TestInstanceValidateConfigDuplicate'`
Expected: FAIL.

- [ ] **Step 3: Implement the two validators**

Each calls the matching decode function (`MountsFromList` / `PortForwardsFromList`) on the model list; on a decode error it skips the check (malformed entries belong to the config-decode path, not this check). It then walks the decoded shapes, computing each identity via `mountIdentity`/`portForwardIdentity`, and on a repeated identity emits `diags.AddAttributeError` on the list attribute path (`path.Root(attrMounts)` / `path.Root(attrPortForwards)`) with `summaryInvalidInstanceConfig` and a detail naming the duplicated identity. Wire both into `ValidateConfig`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/provider/ -run 'TestInstanceValidateConfigDuplicate'`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/provider/resource_instance_validate.go internal/provider/resource_instance_validate_test.go
git commit -m "feat(provider): reject duplicate mounts and port forwards at plan time"
```

---

### Task 3: Plain-mode warning

**Files:**
- Modify: `internal/provider/resource_instance_validate.go` (add `validatePlainMode`, call from `ValidateConfig`)
- Test: `internal/provider/resource_instance_validate_test.go`

**Interfaces:**
- Consumes: `model.Plain` (`types.Bool`), `model.Mounts`, `model.PortForwards`; `attrPlain`/`attrMounts`/`attrPortForwards` constants.
- Produces: `validatePlainMode(model *InstanceModel, diags *diag.Diagnostics)`.

- [ ] **Step 1: Write the failing test**

Add `TestInstanceValidateConfigPlainMode`:
- `plain = true` + non-empty `mounts` → **warning** (severity warning, summary e.g. `"Plain Mode Ignores Mounts"`), not an error.
- `plain = true` + non-empty `port_forwards` → warning.
- `plain = true` + both → warnings.
- `plain = true` + empty/absent mounts and port_forwards → no diagnostics.
- `plain = false` or unknown/null `plain` → no diagnostics (skip).

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/provider/ -run TestInstanceValidateConfigPlainMode`
Expected: FAIL.

- [ ] **Step 3: Implement `validatePlainMode`**

Skip unless `model.Plain` is known and true. If `mounts` is a known, non-empty list, `diags.AddWarning(...)`; same for `port_forwards`. Wording mirrors Lima's "plain mode … will be ignored". Never `AddError`. Wire into `ValidateConfig`.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/provider/ -run TestInstanceValidateConfigPlainMode`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/provider/resource_instance_validate.go internal/provider/resource_instance_validate_test.go
git commit -m "feat(provider): warn when plain mode ignores mounts and port forwards"
```

---

### Task 4: Socket-path budget vs LIMA_HOME (shared helper + ModifyPlan)

**Files:**
- Create: `internal/helpers/socketpath.go` (single source of truth for the budget)
- Modify: `internal/lima/limactl.go` (`validateSocketPath` delegates to the helper), `internal/lima/consts.go` (drop the now-shared constants or alias them)
- Modify: `internal/provider/resource_instance_template.go` (`ModifyPlan` adds the budget check) or a small `resource_instance_planvalidate.go` helper
- Test: `internal/helpers/socketpath_test.go`, `internal/provider/resource_instance_planvalidate_test.go` (or the existing ModifyPlan test file)

**Interfaces:**
- Produces: `helpers.SocketPathExcess(home, name string) int` — returns how many characters Lima's SSH socket path (`<home>/<name>/ssh.sock.<random>`) exceeds `UNIX_PATH_MAX` (104) by, or a non-positive value when it fits; expands a leading `~`/`~/...` in `home`. Constants `helpers.SSHSockSuffix = "/ssh.sock."`, `helpers.SSHSockRandomLen = 16`, `helpers.UnixPathMax = 104`.
- Consumes: `instanceResource.ModifyPlan` has `r.client.LimaHome`, `r.client.NamePrefix`, and `effectiveName(prefix, logical)` (resource_instance.go).

- [ ] **Step 1: Write the failing helper test**

Add `internal/helpers/socketpath_test.go` `TestSocketPathExcess`: short home + short name → non-positive; a long name / long home that pushes `len(home)+1+len(name)+1+len(SSHSockSuffix)+SSHSockRandomLen` to `>= UnixPathMax` → positive excess equal to `total - UnixPathMax + 1`; `home = "~"` and `"~/x"` expand without error. Mirror the cases in `internal/lima/limactl_test.go` `TestValidateSocketPath*`.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/helpers/ -run TestSocketPathExcess`
Expected: FAIL (SocketPathExcess not defined).

- [ ] **Step 3: Implement `helpers.SocketPathExcess`**

Create `internal/helpers/socketpath.go` with the three constants and `SocketPathExcess` (move the `~`-expansion and the total-length formula out of `internal/lima/limactl.go:validateSocketPath` verbatim). Refactor `internal/lima` `validateSocketPath` to call `helpers.SocketPathExcess(home, name)` (note the argument order: home first) and keep its existing `ErrSocketPathTooLong` wording; remove the duplicated constants from `internal/lima/consts.go` (or keep thin aliases if other code references them). Run `go test ./internal/lima/ -run TestValidateSocketPath` and `TestCreateInstance_SocketPathTooLong` to confirm the refactor is behavior-preserving.

- [ ] **Step 4: Write the failing ModifyPlan test**

Add a ModifyPlan test: a plan whose real name (prefix + logical) plus the fake `LimaHome` pushes the socket path over the budget → an error diagnostic on the instance; a short name/home → no budget diagnostic. Use the existing fake client (`fakes_test.go`, `LimaHome: limaHomeDir`) and the ModifyPlan test harness.

- [ ] **Step 5: Run test to verify it fails**

Run: `go test ./internal/provider/ -run TestInstanceModifyPlanSocketPath` (adjust name to the harness)
Expected: FAIL.

- [ ] **Step 6: Implement the ModifyPlan budget check**

In the ModifyPlan path (after the plan model is known and a name is present), compute `real := effectiveName(r.client.NamePrefix, plan.Name)`; if `helpers.SocketPathExcess(r.client.LimaHome, real) > 0`, add an error diagnostic summarizing the socket-path budget (naming name, LIMA_HOME, and the excess), skipping when `plan.Name` is unknown/null. This complements — does not replace — the apply-time `validateSocketPath`.

- [ ] **Step 7: Run test to verify it passes**

Run: `go test ./internal/provider/ -run TestInstanceModifyPlanSocketPath`
Expected: PASS.

- [ ] **Step 8: Full gate + commit**

Run: `make lint && make test_unit`
Expected: lint clean, unit tests pass, coverage still 100%.

```bash
git add internal/helpers/socketpath.go internal/helpers/socketpath_test.go internal/lima/limactl.go internal/lima/consts.go internal/provider/
git commit -m "feat(provider): check socket-path budget against LIMA_HOME at plan time"
```