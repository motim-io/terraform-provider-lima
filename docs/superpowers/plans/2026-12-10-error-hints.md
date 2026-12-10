# Dedicated Error Hints Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Render dedicated, actionable diagnostics for disk-in-use failures and create-time name collisions (plus the remaining unrendered sentinels) instead of raw `limactl` error text.

**Architecture:** The lima Controller classifies `limactl` failures with reason matchers and wraps them with domain sentinels using dual-`%w` (the `CreateDisk`/`ErrDiskExists` pattern). The provider's `serviceError` maps sentinels to dedicated summary/detail diagnostics. No schema changes; applies still fail — hints are additive text.

**Tech Stack:** Go 1.27.4, terraform-plugin-framework (`diag`), existing fake-command test doubles.

**Spec:** `docs/superpowers/specs/2026-12-10-error-hints-design.md`

**Spec corrections (evidence from `external/lima-source`):** the spec assumed disk *delete* hits an in-use error; the provider deletes with `--force` (`cmd/limactl/disk.go` skips the in-use check under `--force`). The real in-use errors are: (1) resizing a disk held by a running instance — `cannot resize disk %#q used by running instance %#q. Please stop the VM instance`; (2) starting an instance whose additional disk is locked by another instance — driver `in use by instance %#q` (`pkg/store/disk.go` `LockForInstance`). Both already name the holding instance, so the spec's best-effort holder enumeration is dropped: surface the error text plus a remedy.

## Global Constraints

- Conventional Commits (`type(scope): description`), English, no AI trailers.
- `//nolint:` prohibited; do not edit `.golangci.yaml`.
- `internal/provider` imports only `internal/domain` — never `internal/lima` (sentinel matching happens in the lima layer; the provider matches domain errors).
- New code: 100% unit coverage via `make test_unit`; `make lint` green.
- Sentinel wrapping preserves `errors.Is` for both the sentinel and the wrapped error (`fmt.Errorf("%w: %w", ErrX, err)`).
- Execute in a dedicated worktree per AGENTS.md; finish with `make automation-merge` + `make automation-worktree-remove`.

## Review Focus

- A wrapped error must still match `errors.Is` for the new sentinel AND the underlying `CommandError` — dual-`%w`, exactly as `CreateDisk` does.
- The in-use reason matcher uses the exact limactl substrings `used by running instance` and `in use by instance`; a resource *name* containing those substrings could false-positive — accepted, but tests pin the exact strings and a negative case.
- New `serviceError` cases must not shadow the existing three (SSH transport, remote limactl not found, broken instance) — keep the existing switch arms first.
- Import hints must name the right resource type and the `<host>/<name>` import-ID shape; a wrong type sends users to the wrong docs page.
- Apply must still fail on every hinted error — no behavior change, only diagnostic text.

---

### Task 1: `ErrDiskInUse` sentinel + classification

**Files:**
- Modify: `internal/domain/errors.go` (disk sentinel block, after `ErrDiskShrink`)
- Modify: `internal/lima/limactl_disk.go` (`isDiskInUse` + wrap in `ResizeDisk`)
- Modify: `internal/lima/limactl_instance.go` (wrap in-use reason in `CreateInstance` and `StartInstance`)
- Modify: `internal/lima/export_test.go` (`IsDiskInUseFunc`)
- Test: `internal/lima/limactl_disk_test.go`, `internal/lima/limactl_instance_test.go`

**Interfaces:**
- Consumes: `isErrorReason(err, sentinel, reason)`, `Controller.Run`, the `ErrDiskShrink` wrap pattern.
- Produces: `domain.ErrDiskInUse error` ("lima disk is in use"); `lima.IsDiskInUseFunc(err error) bool`; `ResizeDisk`/`CreateInstance`/`StartInstance` wrap in-use failures with `ErrDiskInUse`.

- [ ] **Step 1: Write the failing tests**

Disk (fake command emits `time="…" level=fatal msg="cannot resize disk \`d\` used by running instance \`v\`. Please stop the VM instance"`): `ResizeDisk` returns an error with `errors.Is(err, lima.ErrDiskInUse)` true and the original `CommandError` still matchable. Instance (fake start emits `level=fatal msg="in use by instance \`other\`"`): `CreateInstance` and `StartInstance` wrap with `ErrDiskInUse`. Negative: an unrelated error (e.g. `level=fatal msg="instance not found"`) does NOT match `IsDiskInUseFunc`.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/lima -run "InUse" -v`
Expected: FAIL — `ErrDiskInUse` undefined.

- [ ] **Step 3: Implement**

`internal/domain/errors.go`: `ErrDiskInUse = errors.New("lima disk is in use")` with a comment mirroring `ErrDiskShrink`'s ("returned when Lima refuses because a disk is held: resizing a disk used by a running instance, or starting an instance whose additional disk is locked by another instance. The controller wraps the limactl refusal with it.").

`internal/lima/limactl_disk.go`:

```go
// isDiskInUse reports whether err is Lima refusing an operation because a
// disk is held by an instance.
func isDiskInUse(err error) bool {
	return isErrorReason(err, ErrDiskInUse, "used by running instance") ||
		isErrorReason(err, ErrDiskInUse, "in use by instance")
}
```

Wrap in `ResizeDisk` (mirror the `ErrDiskShrink` block: `if err != nil && isDiskInUse(err) { return fmt.Errorf("%w: %w", ErrDiskInUse, err) }`). Wrap the same way in `CreateInstance` and `StartInstance` (the start path surfaces the driver's `in use by instance` refusal). Export `IsDiskInUseFunc` in `export_test.go` following `IsDiskExistsFunc`.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/lima -run "InUse" -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/domain/errors.go internal/lima/limactl_disk.go internal/lima/limactl_instance.go internal/lima/export_test.go internal/lima/limactl_disk_test.go internal/lima/limactl_instance_test.go
git commit -m "feat(lima): classify disk-in-use failures with ErrDiskInUse"
```

---

### Task 2: Create-collision sentinels (instance, network)

**Files:**
- Modify: `internal/domain/errors.go` (`ErrInstanceExists`, `ErrNetworkExists`)
- Modify: `internal/lima/limactl_instance.go` (`isInstanceExists` + wrap in `CreateInstance`/`StartInstance`)
- Modify: `internal/lima/limactl_network.go` (`isNetworkExists` + wrap in `CreateNetwork`)
- Modify: `internal/lima/export_test.go` (`IsInstanceExistsFunc`, `IsNetworkExistsFunc`)
- Test: `internal/lima/limactl_instance_test.go`, `internal/lima/limactl_network_test.go`

**Interfaces:**
- Consumes: `isErrorReason`, the Task 1 wrap pattern.
- Produces: `domain.ErrInstanceExists`, `domain.ErrNetworkExists`; `lima.IsInstanceExistsFunc`, `lima.IsNetworkExistsFunc`; collision wrapping in `CreateInstance`/`StartInstance`/`CreateNetwork`.

Exact limactl strings (from `external/lima-source`): `instance %#q already exists` (start path), `network %#q already exists` (network create). Reason matcher: `"already exists"`, scoped to these commands exactly as `isDiskExists` does.

- [ ] **Step 1: Write the failing tests**

Fake command emits `level=fatal msg="instance \`x\` already exists"` → `CreateInstance`/`StartInstance` wrap with `ErrInstanceExists` (dual-`%w`). Fake network create emits `level=fatal msg="network \`n\` already exists"` → `CreateNetwork` wraps with `ErrNetworkExists`. Negative cases: unrelated errors do not match.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/lima -run "Exists" -v`
Expected: FAIL — sentinels undefined.

- [ ] **Step 3: Implement**

Sentinels: `ErrInstanceExists = errors.New("lima instance already exists")`, `ErrNetworkExists = errors.New("lima network already exists")` with comments mirroring `ErrDiskExists` ("The controller wraps the limactl collision error with it."). Matchers `isInstanceExists`/`isNetworkExists` (reason `"already exists"`), wrap sites mirroring `CreateDisk`/Task 1, exports in `export_test.go`.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/lima -run "Exists" -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/domain/errors.go internal/lima/limactl_instance.go internal/lima/limactl_network.go internal/lima/export_test.go internal/lima/limactl_instance_test.go internal/lima/limactl_network_test.go
git commit -m "feat(lima): classify instance and network create collisions"
```

---

### Task 3: `serviceError` dedicated diagnostics

**Files:**
- Modify: `internal/provider/errors.go` (`serviceError` switch)
- Test: `internal/provider/errors_test.go` (table test) + one resource-level rendering test (e.g. `internal/provider/resource_disk_test.go`)

**Interfaces:**
- Consumes: domain sentinels from Tasks 1–2 plus existing `ErrDiskExists`, `ErrDiskShrink`, `ErrInstanceProtected`.
- Produces: dedicated `(summary, detail)` pairs from `serviceError` for the six new sentinel families.

- [ ] **Step 1: Write the failing tests**

Table test over `serviceError(err, fallbackSummary)`: for each sentinel-wrapped error, assert the exact summary and that the detail contains the remedy fragment. Cases (summary → required detail fragment):

| Sentinel | Summary | Detail fragment |
|---|---|---|
| `ErrDiskInUse` | `Disk In Use` | `stop the holding instance` |
| `ErrDiskExists` | `Disk Already Exists` | `terraform import lima_disk` |
| `ErrInstanceExists` | `Instance Already Exists` | `terraform import lima_instance` |
| `ErrNetworkExists` | `Network Already Exists` | `terraform import lima_network` |
| `ErrDiskShrink` | `Disk Shrink Refused` | `recreate the resource` |
| `ErrInstanceProtected` | `Instance Protected` | `unprotect` |

Plus: existing three cases unchanged (regression rows). Plus one resource-level test: disk `Update` with a fake `ResizeDisk` returning an `ErrDiskInUse`-wrapped error → diagnostic summary `Disk In Use` (proves end-to-end rendering through the fake services).

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/provider -run "ServiceError" -v`
Expected: FAIL — generic summaries returned.

- [ ] **Step 3: Implement**

Add six cases to the `serviceError` switch AFTER the existing three arms. Detail text keeps the original error text (which names the holder / colliding resource) and appends the remedy, e.g. `ErrDiskInUse`: `err.Error() + ". Stop the holding instance first (or remove the disk from its additional_disks), then retry"`. Import hints use the `<host>/<name>` ID shape, e.g. `". The disk exists on the host but is not managed in this state — import it: terraform import lima_disk <host>/<name>"`.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/provider -run "ServiceError|DiskInUse" -v` then `make test_unit`
Expected: PASS, coverage 100% on new code.

- [ ] **Step 5: Commit**

```bash
git add internal/provider/errors.go internal/provider/errors_test.go internal/provider/resource_disk_test.go
git commit -m "feat(provider): dedicated diagnostics for in-use, collision, shrink, and protected errors"
```