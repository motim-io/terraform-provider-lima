# CI Overhaul Implementation Plan — version matrix, SonarQube consolidation, Windows support

> **For agentic workers:** REQUIRED SUB-SKILL: Use subagent-driven-development (recommended) or executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Close the CI gaps exposed by PR #2 (dead acc trigger, lost language guard, docs-check nowhere, incomplete paths, release-on-master-push, failing dependency-review), add a Lima version × OS acceptance matrix (`[macos, ubuntu] × [2.3.0, 2.3.1]` + optional Windows cells), consolidate SonarQube into `ci.yaml` consuming coverage artifacts, and restore Windows support (compile fix + `windows/{amd64,arm64}` release targets + cross-compile check), and make releases registry-ready (Terraform Registry asset contract + GPG signing; registration is a one-time operator act).

**Architecture:** Three phases. **Phase 1** adapts the acceptance tests to Linux hosts (host-arch image, VZ guard, host-native edit config) — the prerequisite for the Linux matrix cells. **Phase 2** restores Windows compilation (platform-specific `SysProcAttr` helper) and the GoReleaser target. **Phase 3** reworks the workflows: acc matrix with per-OS setup, coverage artifacts, SonarQube job moved to `ci.yaml` (consumes artifacts, no `make test` re-run), docs-check at the release gate, language guard in `compat.sh`, dependency-review removed, paths filters completed, release trigger dispatch-only, Windows cross-compile check.

**Tech Stack:** GitHub Actions, mise (go + lima pins), QEMU (brew/apt), SonarSource actions (SHA-pinned), GoReleaser, actionlint, bash.

**Spec:** `docs/superpowers/specs/2026-12-12-ci-overhaul-design.md`

## Global Constraints

- Conventional Commits (`type(scope): description`), English, no AI trailers.
- `mise.toml` is the single source of truth for toolchain versions; CI installs through mise.
- No validation removed without the coverage analysis in the spec; no `//nolint`; `.golangci.yaml` untouched.
- `ci.yaml` uses tag-pinned actions; the SonarQube job keeps SHA pins (convention it carried from `security.yaml`).
- Workflow-level `permissions` with per-job grants.
- Acceptance tests: cleanup in `defer`/`t.Cleanup` always; resource prefix `tf-lima-`.
- Execute in the dedicated Orca worktree (`Oak-V/ci-overhaul-impl`); finish with worktree → `dev` merge → push → remove.
- Phase order matters: Phase 1 before the acc matrix (Linux cells need Linux-ready tests); Phase 2 before the Windows cross-compile check (it would fail on `Setsid`); coverage artifacts (Tasks 7–8) before the SonarQube job (Task 9); the registry-ready release config (Task 16) lands after the GoReleaser (Task 4) and release-trigger (Task 12) edits — same files; **Task 1b (shim dispatch fix) runs before Tasks 2/3/5** — their acceptance verification needs a clean `make test_acc` on mise-shim hosts (the repo pins lima in `mise.toml`).

## Review Focus

- **Linux readiness is empirical:** the Linux cells cannot be fully validated locally (macOS host). Phase 1 keeps macOS green (`make test_acc`); Linux behavior is proven by the post-merge dispatch run (Task 17). Expect an iterate loop (KVM/TCG timeouts, edit semantics).
- **`mise x` override semantics:** verify `mise x "lima@2.3.0" -- limactl --version` prints 2.3.0 before relying on it in the matrix job (Task 8, Step 1). Fallback documented there.
- **SonarQube fork guard:** fork PRs never get `id-token: write` — the job `if:` must exclude them or the auth step fails.
- **Coverage merge:** multiple `.coverage.out` files (unit + acc cells) must merge in the scanner; verify `reportPaths` glob handling (Task 9).
- **Windows cells are best-effort:** they fail on VM tests every run (no nested virtualization). Never make them blocking; never let their failure mask a mac/linux regression (`fail-fast: false` is mandatory).
- **Edit semantics on Linux:** empty `VMType`/`MountType` in an edit config must leave the instance unchanged (`omitempty`). Verified in the Linux cells; if `limactl edit` resets instead of preserving, set the host-native value explicitly instead.
- **One workflow file touched by several tasks:** commit per task, sequentially; run `actionlint` after every ci.yaml/security.yaml/release.yaml/compat.yaml edit.
- **Registry asset contract:** the Terraform Registry is strict — asset names (`..._SHA256SUMS`, `..._manifest.json`, `..._SHA256SUMS.sig`), sha256, GPG binary (not ASCII-armored) signature, RSA/DSA keys (not ECC). Verify against the HashiCorp scaffolding reference (Task 16, Step 1), not memory. The dry-run signing uses a throwaway GPG key — never commit or upload it; delete it after.

---

## Phase 1 — Linux acceptance readiness

### Task 1: Host-arch-aware acceptance test image

**Files:**
- Modify: `internal/lima/test_consts.go` (add the x86_64 image constants)
- Modify: `internal/lima/limactl_instance_acc_test.go` (`testImage()` + new pure helper)
- Modify: `internal/lima/limactl_instance_test.go` (unit test for the pure helper)
- Modify: `internal/lima/service_acc_test.go`, `internal/lima/limactl_snapshot_acc_test.go`, `internal/lima/limactl_acc_test.go` (replace inline image blocks)

**Interfaces:**
- Consumes: nothing.
- Produces: `testImageForArch(goarch string) lima.InstanceImage` (pure); `testImage()` becomes arch-aware; `TestAlpineImageURLX8664` / `TestAlpineImageDigestX8664` constants. Every acceptance test that creates a real VM uses the host-arch image.

**Context:** every acceptance test creates VMs from `lima.TestAlpineImageURL` — an **aarch64-only** Alpine image with `Arch: lima.ArchAARCH64` hardcoded inline (~12 blocks in `service_acc_test.go`, plus `newSnapshotTestConfig`, `createVMInstance`, `buildLinkedResourcesYAML`). On an x86_64 Linux runner the aarch64 image cannot boot. The image must follow the host architecture.

- [ ] **Step 1: Write the failing unit test**

In `internal/lima/limactl_instance_test.go` (package `lima_test` — same package as the acc helpers, mirroring how `TestTestQemuArch` in `limactl_snapshot_test.go` tests `testQemuArch` from an acc file):

```go
func TestTestImageForArch(t *testing.T) {
	t.Parallel()

	cases := []struct {
		goarch string
		want   lima.InstanceImage
	}{
		{"amd64", lima.InstanceImage{
			Location: lima.TestAlpineImageURLX8664,
			Arch:     lima.ArchX86_64,
			Digest:   lima.TestAlpineImageDigestX8664,
		}},
		{"arm64", lima.InstanceImage{
			Location: lima.TestAlpineImageURL,
			Arch:     lima.ArchAARCH64,
			Digest:   lima.TestAlpineImageDigest,
		}},
		{"ppc64le", lima.InstanceImage{ // unknown arch: aarch64 fallback
			Location: lima.TestAlpineImageURL,
			Arch:     lima.ArchAARCH64,
			Digest:   lima.TestAlpineImageDigest,
		}},
	}

	for _, tc := range cases {
		if got := testImageForArch(tc.goarch); got != tc.want {
			t.Errorf("testImageForArch(%q) = %+v, want %+v", tc.goarch, got, tc.want)
		}
	}
}
```

Note: `lima.InstanceImage` has `Variant`/`ArchVariant`/`Kernel`/`Initrd` fields — keep the expected values exhaustive-zeroed if the struct requires it for compilation (exhaustruct applies to test literals; check how existing test literals handle it and mirror). Run: `TF_TEST_TARGET=unit go test ./internal/lima/ -run TestTestImageForArch` — Expected: FAIL (undefined: testImageForArch, TestAlpineImageURLX8664).

- [ ] **Step 2: Add the x86_64 image constants**

In `internal/lima/test_consts.go`, after the existing `TestAlpineImageDigest`:

```go
	// TestAlpineImageURLX8664 is the Alpine Linux x86_64 cloud image URL used
	// in acceptance tests on amd64 hosts.
	TestAlpineImageURLX8664 = "https://dl-cdn.alpinelinux.org/alpine/v3.23/releases/cloud/" +
		"nocloud_alpine-3.23.4-x86_64-uefi-cloudinit-r0.qcow2"

	// TestAlpineImageDigestX8664 is the SHA512 digest for the image above.
	TestAlpineImageDigestX8664 = "sha512:" + "<DIGEST>"
```

Resolve `<DIGEST>` empirically: download the image (`curl -fsSL <url> -o /tmp/alpine-x8664.qcow2`) and run `sha512sum /tmp/alpine-x8664.qcow2`. Cross-check against the digest Alpine publishes (the v3.23 release page or the CDN's `.digests` file if present). The URL filename must be verified against the actual CDN listing — do not assume `nocloud_alpine-3.23.4-x86_64-uefi-cloudinit-r0.qcow2` exists; if the naming differs, use the real filename.

- [ ] **Step 3: Implement the pure helper + arch-aware testImage()**

In `internal/lima/limactl_instance_acc_test.go`, next to `testImage()`:

```go
// testImageForArch returns the Alpine acceptance-test image for a Go
// architecture: amd64 hosts boot the x86_64 image, everything else the
// aarch64 image (the CI runners are amd64/arm64 only).
func testImageForArch(goarch string) lima.InstanceImage {
	if goarch == "amd64" {
		return lima.InstanceImage{
			Location:    lima.TestAlpineImageURLX8664,
			Arch:        lima.ArchX86_64,
			Digest:      lima.TestAlpineImageDigestX8664,
			Variant:     "",
			ArchVariant: "",
			Kernel:      nil,
			Initrd:      nil,
		}
	}

	return lima.InstanceImage{
		Location:    lima.TestAlpineImageURL,
		Arch:        lima.ArchAARCH64,
		Digest:      lima.TestAlpineImageDigest,
		Variant:     "",
		ArchVariant: "",
		Kernel:      nil,
		Initrd:      nil,
	}
}
```

Then `testImage()` becomes `return testImageForArch(runtime.GOARCH)` (add the `runtime` import). Mirror the exhaustive-zeroed fields in the unit test's expected values.

- [ ] **Step 4: Replace every inline image block with testImage()**

All blocks that build `[]lima.InstanceImage{{Location: lima.TestAlpineImageURL, Arch: lima.ArchAARCH64, Digest: lima.TestAlpineImageDigest, ...}}` become `[]lima.InstanceImage{testImage()}`:
- `service_acc_test.go`: the inline blocks (search `TestAlpineImageURL` — ~12 occurrences, including `createVMInstance`).
- `limactl_snapshot_acc_test.go`: `newSnapshotTestConfig`.
- `limactl_acc_test.go`: `buildLinkedResourcesYAML` builds raw YAML with `arch: aarch64` hardcoded — use the image's arch: build the image via `testImage()` and emit `arch: ` + `string(testImage().Arch)` (keep the rest of the YAML identical).

Verify no `TestAlpineImageURL` references remain outside `test_consts.go` and `testImageForArch`: `grep -rn "TestAlpineImageURL" internal/lima/ | grep -v test_consts.go | grep -v testImageForArch` — Expected: only the `testImageForArch` definition lines.

- [ ] **Step 5: Verify**

```bash
TF_TEST_TARGET=unit go test ./internal/lima/ -run TestTestImageForArch   # PASS
make test_unit    # PASS (no regression)
make lint         # PASS
make test_acc     # PASS on macOS (arm64 host still gets the aarch64 image)
```

- [ ] **Step 6: Commit**

```bash
git add internal/lima/
git commit -m "test(lima): select acceptance test image by host architecture"
```

---

### Task 1b: Preserve multi-call dispatch when resolving shims (mise)

**Files:**
- Modify: `internal/lima/limactl.go` (`verifyBinarySafeNamed`)
- Modify: `internal/lima/transport.go` (`LocalTransport.Run`, `execValidatedBinary`)
- Modify: `internal/lima/ssh_transport.go` (SSH transport — same code path, `ssh` binary)
- Modify: `internal/lima/limactl_test.go` (new unit tests)

**Interfaces:**
- Consumes: nothing.
- Produces: a helper function (e.g. `resolveBinaryTarget(path, name string) (execPath, argv0 string, err error)`) that resolves the symlink target, validates it **by name** (must be the expected binary — the `name` parameter: `limactl` or `ssh` — or the `mise` dispatcher; any other name is an error) plus the existing invariants (regular file, not world-writable; the exec'd binary is exactly the validated one, no TOCTOU swap window), and returns the exec path + the `argv[0]` for the child. Parameterized by the binary name — **no hardcoded `limactl`** — so it is reusable for `ssh` and future binaries. When the target is the `mise` dispatcher, the returned `argv[0]` is the invoked binary name (e.g. `limactl`) so the dispatcher runs the correct CLI, and a one-time warning is logged.

**Context:** mise installs `limactl` as a shim — `~/.local/share/mise/shims/limactl` is a symlink to the `mise` binary (multi-call dispatcher; it dispatches by `argv[0]`). `verifyBinarySafeNamed` resolves the symlink and returns the target; `execValidatedBinary` execs the target with `argv[0]` = the target path → mise runs **as mise**, not as limactl. Discovered during Task 1 verification (pre-existing — proven by stash: base code fails identically): 47× `unrecognized Limactl version output: "<mise CalVer>"`, `mise list --json` returning mise's tool list instead of instances. The repo's `mise.toml` pins `lima = "2.3.1"` → every dev machine running `mise install` gets the shim; on hosts where the shim precedes the real binary in PATH, `make test_acc` fails (48 tests, exit 2). The CI matrix (Task 8) installs Lima via mise — currently works only because mise-action puts `installs/lima/X/bin` before `shims` in PATH (an implementation detail, not a guarantee). Brew/direct installs are unaffected (their symlinks resolve to the real binary).

**Fix direction (refined by operator 2026-12-12; feasibility verified empirically):** all logic lives in one helper function, parameterized by the binary name (no hardcoded `limactl`) so it is reusable for `ssh` and future binaries:

1. Resolve the symlink (iteratively, for chained symlinks) to the final target.
2. **Name validation (security tightening, operator decision):** the resolved target's basename must be the expected binary name (the `name` parameter: `limactl` for LocalTransport, `ssh` for SSHTransport) or `mise` (the known multi-call dispatcher). Any other name → error — a symlink pointing at an unexpected binary is rejected. Keep the existing checks (regular file, not world-writable) on the resolved target.
3. **Shim case (target basename = `mise`):** log a warning — **once per transport instance** (a per-call warning would be noise; the provider resolves the binary on every call) — via the provider's logging facility, and exec the validated target with `argv[0]` = the invoked name (the original path's basename, e.g. `limactl`). mise dispatches by `argv[0]` → runs the correct CLI. Once-guard mechanism (controller ruling, 2026-12-12): a `sync.Once` **field on each transport** (`LocalTransport.shimWarn`, `SSHTransport.shimWarn`) — NOT package-level state, because `gochecknoglobals` (enabled, no settings support) flags every package-level `var` except fixed exceptions, and AGENTS.md prohibits `//nolint` / `.golangci.yaml` edits / new exceptions. The helper stays PURE (no logging inside it); the transport emits the warning when it detects the dispatcher case (`argv0 != execPath` — airtight: the dispatcher returns the invoked basename vs the absolute mise path; every other case returns equal values). In production each transport is built once per process, so per-instance is effectively per-process (and per-binary is arguably more correct — `ssh` vs `limactl` are different binaries).
4. **`argv[0]` must be the invoked binary name, NOT the mise tool name.** Verified 2026-12-12: `exec -a limactl mise list` → the correct instance list; `exec -a lima mise list` → dispatches to the `lima` wrapper script (1.6KB, vs. the 35MB `limactl` CLI) and breaks (`instance 'default' is stopped...`). The mise `lima` tool installs both `lima` (wrapper) and `limactl` (CLI); only `limactl` is what the provider invokes. (`--version` masks the difference — the wrapper delegates it and prints `limactl version 2.3.1`.)
5. Go's os/exec: `exec.CommandContext(ctx, resolvedPath)` + `cmd.Args = append([]string{invokedBase}, args...)` — `cmd.Path` is what gets exec'd (exactly the validated target, no TOCTOU swap window); `Args[0]` is what the child sees as argv[0].
6. The change must keep golangci-lint (112 linters, no `//nolint`) clean — gosec G204 scrutinizes subprocess args; the basename is derived from the validated path, not from raw user input.

- [ ] **Step 1: RED — unit tests for shim dispatch**

Unit tests in a temp dir, following the existing patterns in `limactl_test.go` (world-writable/symlink tests ~lines 194–270; `resolveSymlink` tests ~line 2364). Test-design ruling (controller, 2026-12-12, after the implementer verified empirically): a shebang shell script CANNOT observe argv[0] — the kernel replaces argv with `[interpreter, scriptPath, args[1:]]` — so the dispatch assertion lives at the levels that do not need a spawned process, plus a real end-to-end exec. (A compiled-Go fake dispatcher was considered and rejected: a new pattern for this repo — no test compiles anything — plus a go-toolchain/GOCACHE dependency in unit tests.)

- **Shim dispatch (helper level):** a file named `mise` + a symlink named `limactl` pointing to it; `resolveBinaryTarget(symlink, "limactl")` returns the resolved exec path + `argv0` = `limactl` (the invoked name), not the target's own path.
- **Shim dispatch (exec construction):** `execValidatedBinary` builds `cmd.Path` = validated target and `cmd.Args[0]` = invoked name — documented os/exec semantics guarantee `Args[0]` becomes the child's argv[0].
- **Shim dispatch (transport end-to-end):** run the transport against a REAL symlink to a fake `mise` script echoing fixed output; assert the output — proves the full exec path works through the shim (the script cannot observe argv[0]; that is covered by the two levels above).
- **Name validation:** a symlink `limactl` pointing at a binary with an unrelated name (e.g. `evil`) → the transport returns an error (a distinct "unexpected resolved binary" sentinel error, not `ErrWorldWritableBinary`).
- **Existing invariant survives:** a symlink whose target is world-writable is still rejected (`ErrWorldWritableBinary`).

Also assert the warning behavior for the dispatcher case: the warning IS emitted when the transport detects the shim case (`argv0 != execPath`), and is NOT emitted for a non-dispatcher case (no false positive) — capture the log output. The once-guard is a per-transport-instance `sync.Once` field; test the warning emission on a fresh transport instance and leave the once-dedup across calls to review (a zero-value transport rebuilds per call in the unit-test construction pattern).

- [ ] **Step 2: GREEN — implement argv[0] preservation**

Implement the helper function (e.g. `resolveBinaryTarget(path, name string) (execPath, argv0 string, err error)`) encapsulating steps 1–5: resolve symlinks iteratively, validate the target's basename (the `name` parameter or `mise` — error otherwise), keep the regular-file / world-writable checks, and return the exec path + `argv[0]` (invoked basename for the dispatcher case, resolved path otherwise). The helper stays PURE — no logging inside it. Wire it into `verifyBinarySafeNamed` / both transports (`LocalTransport.Run`, `SSHTransport.Run`) so the helper is the single source of this logic. Keep the resolved path as `cmd.Path` (exec exactly what was validated). The shim warning is emitted by each transport via a per-instance `sync.Once` field (`shimWarn`) when it detects the dispatcher case (`argv0 != execPath`) — per-instance, not package-level, because `gochecknoglobals` forbids package-level `var` and AGENTS.md prohibits lint exceptions (controller ruling, 2026-12-12).

- [ ] **Step 3: Regression — clean acceptance run**

`make test_acc` must pass on this host **without** the PATH workaround (the shim precedes the real binary here — the real-world proof). `make test_unit` + `make lint` PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/lima/
git commit -m "fix(lima): preserve multi-call dispatch when resolving shims"
```

---

### Task 2: VZ guard for the macOS-only snapshot test

**Files:**
- Modify: `internal/lima/acc_helpers_test.go` (new `requireVZ` helper)
- Modify: `internal/lima/limactl_snapshot_acc_test.go` (apply the guard)

**Interfaces:**
- Consumes: nothing.
- Produces: `requireVZ(t *testing.T)` — skips unless `runtime.GOOS == "darwin"` (Virtualization.framework is macOS-only; Linux hosts run Lima through QEMU).

**Context:** `TestAccSnapshotUnsupportedOnVZ` creates a VZ instance and `t.Fatal`s on create error — on Linux the VZ driver does not exist and the test fails. The guard follows the existing `requireQemuSnapshots` pattern (skip helper in the acc test files).

- [ ] **Step 1: Add the guard helper**

In `internal/lima/acc_helpers_test.go` (add the `runtime` import):

```go
// requireVZ skips the test unless the Virtualization.framework driver is
// available. VZ is macOS-only; Linux hosts run Lima through QEMU, so a VZ
// scenario cannot exist there.
func requireVZ(t *testing.T) {
	t.Helper()

	if runtime.GOOS != "darwin" {
		t.Skip("skipping VZ test (Virtualization.framework is macOS-only)")
	}
}
```

- [ ] **Step 2: Apply to TestAccSnapshotUnsupportedOnVZ**

In `limactl_snapshot_acc_test.go`, after `helpers.SkipTestAcc(t)` in `TestAccSnapshotUnsupportedOnVZ`:

```go
	helpers.SkipTestAcc(t)
	requireVZ(t)
	t.Parallel()
```

- [ ] **Step 3: Verify**

```bash
make test_unit   # PASS
make lint        # PASS
make test_acc    # PASS on macOS (the test still runs there)
```

- [ ] **Step 4: Commit**

```bash
git add internal/lima/acc_helpers_test.go internal/lima/limactl_snapshot_acc_test.go
git commit -m "test(lima): guard the VZ snapshot test to macOS hosts"
```

---

### Task 3: Host-native VM/mount types in edit acceptance tests

**Files:**
- Modify: `internal/lima/acc_helpers_test.go` (pure helpers + unit tests)
- Modify: `internal/lima/limactl_instance_acc_test.go` (`editInstance`)
- Modify: `internal/lima/service_acc_test.go` (`editVMInstance`)
- Modify: `internal/lima/limactl_info_acc_test.go` (`operateInstance`)

**Interfaces:**
- Consumes: nothing.
- Produces: `hostEditVMType(goos string) lima.InstanceType` and `hostEditMountType(goos string) lima.MountType` — pure, unit-testable; darwin returns `InstanceTypeVZ` / `MountTypeReverseSSHFS` (current behavior), everything else returns the zero value (`""` → `omitempty` → the field is omitted from the edit YAML → `limactl edit` preserves the instance's host-native value: qemu + 9p-default on Linux).

**Context:** three edit helpers hardcode `cfg.VMType = lima.InstanceTypeVZ` and `cfg.MountType = lima.MountTypeReverseSSHFS`. On Linux, `vz` is not a valid VM type (the edit fails — fatally in `operateInstance`, silently in the soft edits). `InstanceConfig.VMType`/`MountType` are value types with `yaml:"...,omitempty"` (`internal/domain/types.go:735,738`), so the zero value omits the field.

- [ ] **Step 1: Write the failing unit tests**

In `internal/lima/acc_helpers_test.go` — wait, unit tests live in non-acc files; put them in `internal/lima/limactl_instance_test.go` (package `lima_test`, same pattern as Task 1):

```go
func TestHostEditVMType(t *testing.T) {
	t.Parallel()

	if got := hostEditVMType("darwin"); got != lima.InstanceTypeVZ {
		t.Errorf("hostEditVMType(darwin) = %q, want %q", got, lima.InstanceTypeVZ)
	}
	if got := hostEditVMType("linux"); got != "" {
		t.Errorf("hostEditVMType(linux) = %q, want empty (host-native)", got)
	}
}

func TestHostEditMountType(t *testing.T) {
	t.Parallel()

	if got := hostEditMountType("darwin"); got != lima.MountTypeReverseSSHFS {
		t.Errorf("hostEditMountType(darwin) = %q, want %q", got, lima.MountTypeReverseSSHFS)
	}
	if got := hostEditMountType("linux"); got != "" {
		t.Errorf("hostEditMountType(linux) = %q, want empty (host-native)", got)
	}
}
```

Run: `TF_TEST_TARGET=unit go test ./internal/lima/ -run 'TestHostEdit'` — Expected: FAIL (undefined).

- [ ] **Step 2: Implement the helpers**

In `internal/lima/acc_helpers_test.go`:

```go
// hostEditVMType returns the VM type an acceptance-test edit should set for a
// host OS: VZ on macOS (exercising the vz path), the zero value elsewhere —
// omitempty drops the field and limactl edit preserves the instance's
// host-native type (qemu on Linux).
func hostEditVMType(goos string) lima.InstanceType {
	if goos == "darwin" {
		return lima.InstanceTypeVZ
	}

	return ""
}

// hostEditMountType returns the mount type an acceptance-test edit should set
// for a host OS: reverse-sshfs on macOS, the zero value elsewhere (the field
// is omitted and the instance's host-native mount is preserved).
func hostEditMountType(goos string) lima.MountType {
	if goos == "darwin" {
		return lima.MountTypeReverseSSHFS
	}

	return ""
}
```

- [ ] **Step 3: Apply to the three edit helpers**

Replace `cfg.VMType = lima.InstanceTypeVZ` with `cfg.VMType = hostEditVMType(runtime.GOOS)` and `cfg.MountType = lima.MountTypeReverseSSHFS` with `cfg.MountType = hostEditMountType(runtime.GOOS)` in:
- `editInstance` (`limactl_instance_acc_test.go`)
- `editVMInstance` (`service_acc_test.go`)
- `operateInstance` (`limactl_info_acc_test.go`) — the hard one (`t.Fatal` on edit error); on Linux the edit must now succeed with the fields omitted.

Add the `runtime` import where missing.

- [ ] **Step 4: Verify**

```bash
TF_TEST_TARGET=unit go test ./internal/lima/ -run 'TestHostEdit'  # PASS
make test_unit   # PASS
make lint        # PASS
make test_acc    # PASS on macOS (edits still set VZ + reverse-sshfs)
```

- [ ] **Step 5: Commit**

```bash
git add internal/lima/
git commit -m "test(lima): keep host-native vm and mount types in edit acceptance tests"
```

---

## Phase 2 — Windows support

### Task 4: Platform-specific SysProcAttr + GoReleaser windows/{amd64,arm64}

**Files:**
- Create: `internal/lima/transport_unix.go`, `internal/lima/transport_windows.go`
- Modify: `internal/lima/transport.go` (line ~98), `internal/lima/ssh_transport.go` (line ~285)
- Modify: `.goreleaser.yaml`

**Interfaces:**
- Consumes: nothing.
- Produces: `newSysProcAttr() *syscall.SysProcAttr` — platform-split; the transports no longer reference `syscall` directly. GoReleaser builds `windows/{amd64,arm64}` again.

**Context:** `cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}` appears in both transports — `Setsid` is Unix-only, so the package does not compile for Windows (the only `syscall` usage in production code, verified). The Unix intent: detach the child from the controlling terminal so Lima never reads from a terminal (which would hang Terraform). The Windows analogue: isolate the child from the console's Ctrl+C events (`CREATE_NEW_PROCESS_GROUP`); stdin is already an explicit pipe, never the terminal. Verified (2026-12-12): no test file references `syscall` or `golang.org/x/sys` — `GOOS=windows go vet ./...` (which compiles test files) passes once the transports are split. Both Windows arches ship: Lima publishes official `Windows-ARM64` binaries (verified in the v2.3.1 release assets), Go 1.27.5 supports `windows/arm64`, and the codebase has no arch-specific production code — the GOOS-based split covers both arches with one build-tagged file.

- [ ] **Step 1: Red — verify the Windows build fails**

Run: `GOOS=windows GOARCH=amd64 go build ./...` — Expected: FAIL (`syscall.SysProcAttr.Setsid undefined`). This is the failing "test" for this task.

- [ ] **Step 2: Create the platform helpers**

`internal/lima/transport_unix.go`:

```go
//go:build !windows

package lima

import "syscall"

// newSysProcAttr detaches the child process from the controlling terminal so
// Lima never reads from a terminal (which would hang Terraform). Setsid puts
// the child in a new session with no controlling terminal.
func newSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
```

`internal/lima/transport_windows.go`:

```go
//go:build windows

package lima

import "syscall"

// newSysProcAttr isolates the child from the console's Ctrl+C events — the
// Windows analogue of the Unix Setsid detachment. The child's stdin is an
// explicit pipe (never the terminal), so terminal reads are already
// impossible; process-group isolation covers signal propagation.
func newSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}
```

- [ ] **Step 3: Use the helper in both transports**

In `transport.go` and `ssh_transport.go`: replace `cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}` with `cmd.SysProcAttr = newSysProcAttr()`. Remove the `syscall` import from each file if no other usage remains (`grep -n "syscall\." internal/lima/transport.go internal/lima/ssh_transport.go`).

- [ ] **Step 4: Green — verify both platforms compile**

```bash
GOOS=windows GOARCH=amd64 go build ./...   # PASS
GOOS=windows GOARCH=arm64 go build ./...   # PASS
GOOS=windows go vet ./...                  # PASS (includes test files)
go build ./...                             # PASS (host)
make test_unit                             # PASS (no behavior change on Unix)
make lint                                  # PASS
make test_acc                              # PASS on macOS (transport unchanged on Unix)
```

- [ ] **Step 5: Restore windows/{amd64,arm64} in GoReleaser**

In `.goreleaser.yaml` `builds`: add `windows` to `goos` and replace the exclusion comment with:

```yaml
    goos:
      - linux
      - darwin
      - windows
```

`goarch` stays `[amd64, arm64]` — the cross product yields six builds, restoring **both** `windows/amd64` and `windows/arm64` (operator decision 2026-12-12: Lima ships official Windows-ARM64 binaries; the provider is arch-agnostic Go). The old comment block "windows/amd64 is temporarily excluded..." is removed — the platforms are restored per spec `2026-12-12-ci-overhaul-design.md`.

- [ ] **Step 6: Commit (two commits)**

```bash
git add internal/lima/transport_unix.go internal/lima/transport_windows.go internal/lima/transport.go internal/lima/ssh_transport.go
git commit -m "feat(lima): support windows hosts in command transports"

git add .goreleaser.yaml
git commit -m "build(repo): restore windows amd64 and arm64 release targets"
```

---

### Task 5: Windows-compatible acceptance test home

**Files:**
- Modify: `internal/lima/acc_helpers_test.go` (`accHome`)

**Interfaces:**
- Consumes: nothing.
- Produces: `accHome()` works on Windows hosts (the optional Windows acc cells need it before they produce any signal).

**Context:** `accHome()` calls `os.MkdirTemp("/tmp", "lima-test-")`. Windows has no `/tmp`. The `/tmp` choice exists because Lima's UNIX socket path limit (UNIX_PATH_MAX=104) makes `t.TempDir()` too long on macOS — a Unix-only constraint. Lima on Windows does not use UNIX socket paths, so `os.TempDir()` is fine there.

- [ ] **Step 1: Adapt accHome**

In `acc_helpers_test.go`:

```go
func accHome(t *testing.T) string {
	t.Helper()

	// A lint rule (usetesting) requires t.TempDir() in tests; it is exempted
	// for the acceptance test files only. See the exclusions section in
	// .golangci.yaml.
	dir := "/tmp"
	if runtime.GOOS == "windows" {
		// Windows has no /tmp. The UNIX socket path limit that forces /tmp on
		// macOS does not apply there (Lima uses no UNIX sockets on Windows),
		// so the per-user temp dir is fine.
		dir = os.TempDir()
	}

	home, err := os.MkdirTemp(dir, "lima-test-")
	if err != nil {
		t.Fatalf("create per-test Lima home: %v", err)
	}

	t.Cleanup(func() {
		_ = os.RemoveAll(home)
	})

	return home
}
```

(Keep the existing comment block above the function; update it to mention the Windows branch. `runtime` import added in Task 2 — already present.)

- [ ] **Step 2: Verify**

```bash
make test_unit   # PASS
make lint        # PASS
make test_acc    # PASS on macOS (darwin branch unchanged: /tmp)
GOOS=windows go vet ./internal/lima/   # PASS (compiles)
```

- [ ] **Step 3: Commit**

```bash
git add internal/lima/acc_helpers_test.go
git commit -m "test(lima): use a windows-compatible temp dir for acceptance homes"
```

---

## Phase 3 — CI overhaul

### Task 6: Language guard in compat.sh + stale comment fix

**Files:**
- Modify: `scripts/compat.sh`

**Interfaces:**
- Consumes: `examples/**/*.tf` (the guard's target).
- Produces: an ASCII-only pre-check that runs before any CLI download, locally (`make compat`) and in CI (compat workflow). The stale "Same shape as the examples CI job" comment (~line 137) is replaced — the `examples` job no longer exists.

**Context:** the language guard lived in the ci.yaml `examples` job (commit `b5f7a8e`); `ec695b5` removed that job when the compatibility matrix replaced it, losing the guard. The guard enforces the English-only rule for user-facing examples (AGENTS.md).

- [ ] **Step 1: Add the guard pre-check**

In `scripts/compat.sh`, after the platform detection block and **before** the CLI resolution section (the guard must fail before any download). The script runs under `set -euo pipefail`, so handle grep's exit codes explicitly (0 = found = bad, 1 = clean = good, >1 = guard error):

```bash
# --- language guard (English-only examples) ------------------------------------
# User-facing examples must be English (AGENTS.md). Runs before any CLI
# download: the cheapest check first.
set +e
LC_ALL=C grep -rn '[^ -~]' "${REPO_ROOT}/examples/" --include='*.tf'
guard_code=$?
set -e
if [ "${guard_code}" -gt 1 ]; then
  die "language guard failed to run (grep exit ${guard_code})"
fi
if [ "${guard_code}" -eq 0 ]; then
  die "non-ASCII characters found in examples/ — user-facing docs must be English (AGENTS.md)"
fi
```

- [ ] **Step 2: Fix the stale comment**

The dev_overrides comment (~line 137) starts "Same shape as the examples CI job:" — the `examples` job no longer exists. Rephrase to describe the config on its own terms (dev_overrides points the provider at the repo's `bin/`; no init is ever run).

- [ ] **Step 3: Verify**

```bash
bash scripts/compat.sh    # PASS (guard passes on the clean tree; matrix runs)
```

Fixture test: create `examples/basic/tmp-guard-fixture.tf` containing `# çãõ`, run `bash scripts/compat.sh` — Expected: dies with the non-ASCII message **before** downloading any CLI. Remove the fixture, re-run — Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add scripts/compat.sh
git commit -m "ci(repo): restore language guard as compat script pre-check"
```

---

### Task 7: Unit job coverage artifact

**Files:**
- Modify: `.github/workflows/ci.yaml` (`unit` job)

**Interfaces:**
- Consumes: `.coverage.out` produced by `make test_unit`.
- Produces: artifact `coverage-unit` consumed by the SonarQube job (Task 9).

- [ ] **Step 1: Add the upload step**

After the "Unit tests" step in the `unit` job:

```yaml
      - name: Upload coverage
        uses: actions/upload-artifact@v7
        with:
          name: coverage-unit
          path: .coverage.out
          if-no-files-found: error
```

(Use the current major of `actions/upload-artifact` — v7 at plan time; tag-pin per ci.yaml convention. Verify the major at implementation time.)

- [ ] **Step 2: Validate + commit**

```bash
actionlint .github/workflows/ci.yaml
git add .github/workflows/ci.yaml
git commit -m "ci(repo): upload unit test coverage artifact"
```

---

### Task 8: Acceptance matrix job (OS × Lima version, optional Windows)

**Files:**
- Modify: `.github/workflows/ci.yaml` (`acc` job — full replacement)

**Interfaces:**
- Consumes: `mise.toml` (go + lima pins); Phase 1 test adaptations.
- Produces: matrix `[macos-latest, ubuntu-latest] × [Lima 2.3.0, 2.3.1]` (blocking) + 2 optional `windows-latest` cells; artifacts `coverage-acc-<os>-lima-<version>` consumed by Task 9.

- [ ] **Step 1: Verify the mise override mechanism locally**

```bash
mise install "lima@2.3.0"
mise x "lima@2.3.0" -- limactl --version    # Expected: prints 2.3.0 (explicit version overrides the project pin)
```

If `mise x` does **not** override the project pin, use the fallback for the test step: edit `mise.toml` CI-locally before `jdx/mise-action` (`sed -i.bak "s/^lima = .*/lima = \"${LIMA_VERSION}\"/" mise.toml` with `LIMA_VERSION` from the matrix) — the workspace is throwaway; never commit the edit.

Also verify mise can install lima for Windows (`mise install "lima@2.3.1"` on a Windows host is not available locally — check the mise aqua backend mapping for `lima-2.3.1-Windows-AMD64.zip`; if mise cannot install lima on Windows, note it: the optional cells will fail at install, which is tolerated but makes them noise-only — report to the operator).

- [ ] **Step 2: Replace the acc job**

```yaml
  acc:
    name: Acceptance tests (${{ matrix.os }}, Lima ${{ matrix.lima }})
    # Release gate (PRs to master/staging) + on demand: real Lima VMs are
    # heavy and do not run on every dev push.
    if: github.event_name == 'pull_request' || github.event_name == 'workflow_dispatch'
    runs-on: ${{ matrix.os }}
    timeout-minutes: 60
    # Windows cells are best-effort: hosted Windows runners lack nested
    # virtualization, so VM-backed tests fail as an environment constant.
    continue-on-error: ${{ matrix.experimental }}
    strategy:
      # A failing optional cell must never cancel the blocking ones.
      fail-fast: false
      matrix:
        os: [macos-latest, ubuntu-latest]
        lima: ["2.3.0", "2.3.1"]
        experimental: [false]
        include:
          - os: windows-latest
            lima: "2.3.0"
            experimental: true
          - os: windows-latest
            lima: "2.3.1"
            experimental: true
    env:
      # Mise setting (not an action input): install only go + lima here.
      MISE_ENABLE_TOOLS: go,lima
    steps:
      - uses: actions/checkout@v5
      # mise.toml is the single source of truth: go + lima at the pinned
      # versions. The matrix cell installs its own lima version below.
      - uses: jdx/mise-action@v5
        with:
          cache_key_prefix: mise-v1-go-lima
      - name: Install Lima ${{ matrix.lima }}
        run: mise install "lima@${{ matrix.lima }}"
      - name: Install QEMU (macOS)
        if: runner.os == 'macOS'
        run: brew install qemu
      - name: Install QEMU (Linux)
        if: runner.os == 'Linux'
        run: |
          sudo apt-get update
          sudo apt-get install -y qemu-utils qemu-system-x86
      - name: Probe KVM (Linux)
        if: runner.os == 'Linux'
        run: ls -l /dev/kvm 2>/dev/null || echo "no KVM: Lima falls back to TCG (slow)"
      - name: Acceptance tests (macOS, Linux)
        if: runner.os != 'Windows'
        # mise x pins the cell's lima version for the test run (Step 1
        # verified the override; fallback: CI-local mise.toml edit).
        run: mise x "lima@${{ matrix.lima }}" -- make test_acc
      - name: Acceptance tests (Windows)
        if: runner.os == 'Windows'
        shell: bash
        env:
          TF_TEST_TARGET: acc
        run: mise x "lima@${{ matrix.lima }}" -- go test -race -coverprofile .coverage.out ./internal/... -timeout 10m
      # Windows cells do not upload coverage: the cells fail on VM tests by
      # design (no nested virtualization), so their coverage is partial.
      - name: Upload coverage
        if: runner.os != 'Windows'
        uses: actions/upload-artifact@v7
        with:
          name: coverage-acc-${{ matrix.os }}-lima-${{ matrix.lima }}
          path: .coverage.out
          if-no-files-found: error
```

Notes:
- The Windows test step runs `go test` directly (not `make test_acc`): Windows runners have no `make`, and `clean_lima` needs `jq`/`xargs` (Unix tools). Fresh runners need no cleanup.
- `qemu-system-x86` (apt) provides `qemu-system-x86_64` + `qemu-img` (via `qemu-utils`), matching `requireQemuSnapshots`'s `testQemuArch` lookup on amd64 hosts.
- The dead `schedule` condition and the "Real Lima VMs need macOS; run weekly" comment are gone with the replacement.

- [ ] **Step 3: Validate + commit**

```bash
actionlint .github/workflows/ci.yaml
git add .github/workflows/ci.yaml
git commit -m "ci(repo): run acceptance matrix across os and lima versions"
```

---

### Task 9: SonarQube job — move to ci.yaml, consume coverage artifacts

**Files:**
- Modify: `.github/workflows/ci.yaml` (add `sonarqube` job)
- Modify: `.github/workflows/security.yaml` (remove the `sonarqube` job)

**Interfaces:**
- Consumes: artifacts `coverage-unit` (Task 7) + `coverage-acc-*` (Task 8); the SonarQube Cloud project binding (operator-confirmed).
- Produces: the `sonarqube` job in `ci.yaml` — dev pushes (unit-only coverage) + release PRs (full coverage) + dispatch. Report-only.

- [ ] **Step 1: Resolve the download-artifact SHA pin**

`security.yaml` SHA-pins every action; the moved job keeps that convention. Resolve the current major of `actions/download-artifact` (v8 at plan time) to its commit SHA: `git ls-remote https://github.com/actions/download-artifact 'refs/tags/v8*'` or `gh api repos/actions/download-artifact/commits/<tag> --jq .sha`. Reuse the existing pins from `security.yaml`: checkout `3d3c42e5aac5ba805825da76410c181273ba90b1` (v7.0.1), auth `b372e2c2930aadfcc4f4399446da1e12772709ad` (v1.2.0), scan `70bad232163b09d998ea0707ee80c0ec80798c16` (v8.5.1).

- [ ] **Step 2: Add the job to ci.yaml**

```yaml
  sonarqube:
    name: SonarQube Cloud
    runs-on: ubuntu-latest
    timeout-minutes: 15
    # Dev pushes (unit-only coverage — acc is release-gated) + release PRs
    # (full coverage) + dispatch. Fork PRs are excluded: GitHub does not
    # grant id-token: write to fork workflows, and the exchange must fail
    # closed there.
    # always() is required, not decorative: on dev pushes `acc` is skipped,
    # and a skipped need skips the dependent job by default (GitHub docs: "If
    # a job fails or is skipped, all jobs that need it are skipped unless the
    # jobs use a conditional expression that causes the job to continue").
    # !cancelled() keeps a cancelled run from scanning. needs.unit.result
    # gates on the coverage producer (a failed unit job uploads no artifact).
    # acc's result is deliberately NOT checked: partial coverage from the
    # cells that passed is still worth scanning.
    if: >-
      ${{ always() && !cancelled() &&
      needs.unit.result == 'success' &&
      (github.event_name != 'pull_request' ||
      github.event.pull_request.head.repo.full_name == github.repository) }}
    needs: [unit, acc]
    permissions:
      id-token: write # lets the job request a GitHub OIDC token
      contents: read
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          fetch-depth: 0 # full history for analysis relevancy
          persist-credentials: false
      - name: Download unit coverage
        uses: actions/download-artifact@<DOWNLOAD_SHA> # v8
        with:
          name: coverage-unit
          path: coverage
      - name: Download acceptance coverage
        # acc is skipped on dev pushes (release-gated): no acc artifacts exist.
        if: github.event_name != 'push'
        uses: actions/download-artifact@<DOWNLOAD_SHA> # v8
        with:
          pattern: coverage-acc-*
          path: coverage-acc
      # Secretless OIDC: exchange the GitHub OIDC token for a short-lived,
      # project-scoped SonarQube token. Right before the scan (the token is
      # short-lived); the job no longer runs tests, so there is no slow step
      # between auth and scan.
      - uses: SonarSource/sonarqube-auth-action@b372e2c2930aadfcc4f4399446da1e12772709ad # v1.2.0
        id: auth
      - name: SonarQube Scan
        uses: SonarSource/sonarqube-scan-action@70bad232163b09d998ea0707ee80c0ec80798c16 # v8.5.1
        with:
          args: >
            -Dsonar.organization=${{ steps.auth.outputs.organization }}
            -Dsonar.projectKey=${{ steps.auth.outputs.project-key }}
            -Dsonar.go.coverage.reportPaths=coverage/.coverage.out,coverage-acc/*/.coverage.out
```

Notes:
- No `MISE_ENABLE_TOOLS`, no mise step, no qemu, no `make test`: the job consumes artifacts only. The scanner needs a JRE — `ubuntu-latest` images ship one; verify during the first run (Task 17) and add a Java setup step only if the scan fails on it.
- `needs: [unit, acc]` + `always()`: on dev pushes `acc` is skipped — without `always()` the skip propagates down the dependency chain and sonarqube would never run on dev pushes (GitHub docs, verified 2026-12-12). acc's own result is not part of the `if:` — partial coverage is still scanned.
- The acc download uses `pattern` WITHOUT `merge-multiple`: every cell uploads a file named `.coverage.out` — merging would collide on identical basenames. Per-artifact subdirectories + the `coverage-acc/*/.coverage.out` glob avoids that. Verify the scanner merges multiple report files and accepts the glob; fallback — flatten with a `find`/`mv` step (renaming each file) before the scan.
- Pattern no-match (all acc cells failed): v8 fails on a missing `name` but the pattern path is expected to be lenient (downloads nothing); verify during the dispatch run — if it fails, the step needs a guard or `continue-on-error` with justification.
- The SonarSource actions stay `uses:` references: with dependency-review removed (Task 13), nothing flags their LGPL-3.0 license anymore.

- [ ] **Step 3: Remove the job from security.yaml**

Delete the `sonarqube` job (lines ~110–148) from `security.yaml`. The workflow header comment does not mention SonarQube (it names govulncheck, CodeQL, dependency review) — Task 13 updates it after both removals.

- [ ] **Step 4: Validate + commit**

```bash
actionlint .github/workflows/ci.yaml .github/workflows/security.yaml
git add .github/workflows/ci.yaml .github/workflows/security.yaml
git commit -m "ci(repo): move sonarqube analysis to ci workflow, consume matrix coverage"
```

---

### Task 10: Docs-check job at the release gate

**Files:**
- Modify: `.github/workflows/ci.yaml` (add `docs-check` job)

**Interfaces:**
- Consumes: `templates/`, `docs/`, the provider schema (via `make docs-check`).
- Produces: a `docs-check` job running only on release PRs.

- [ ] **Step 1: Add the job**

```yaml
  docs-check:
    name: Docs check
    runs-on: ubuntu-latest
    timeout-minutes: 15
    # Release gate: docs drift matters at the release boundary, not on every
    # dev push (tfplugindocs regeneration is not free).
    if: github.event_name == 'pull_request'
    steps:
      - uses: actions/checkout@v5
      - uses: actions/setup-go@v6
        with:
          go-version-file: go.mod
          cache: true
      - name: Docs check
        run: make docs-check
```

(`make docs-check` regenerates docs via `go tool tfplugindocs` + `cmd/docgen` and diffs — the anti-drift gate. tfplugindocs is a go.mod tool dependency, so setup-go with `go-version-file` suffices.)

- [ ] **Step 2: Validate + commit**

```bash
actionlint .github/workflows/ci.yaml
git add .github/workflows/ci.yaml
git commit -m "ci(repo): add docs drift check at the release gate"
```

---

### Task 11: Complete the workflow paths filters

**Files:**
- Modify: `.github/workflows/ci.yaml`, `.github/workflows/security.yaml`, `.github/workflows/compat.yaml`, `.github/workflows/release.yaml`

**Interfaces:**
- Consumes: nothing.
- Produces: every workflow fires for changes that can affect it (Q6).

- [ ] **Step 1: Add the missing paths**

- `ci.yaml`: add `Makefile`, `mise.toml` to both push and pull_request (the jobs run make targets and install tools from them). Add `templates/**`, `docs/**` to the pull_request paths only — the docs-check job is PR-only, so push paths would fire lint+unit for changes nothing on push consumes (schema changes are already covered by `**.go`).
- `security.yaml` (both): add `Makefile`, `mise.toml`.
- `compat.yaml` (both): add `scripts/**`, `Makefile` (the job runs `scripts/compat.sh`, which runs `make build`).
- `release.yaml` (push): add `.releaserc.json` (semantic-release config).

- [ ] **Step 2: Validate + commit**

```bash
actionlint .github/workflows/*.yaml
git add .github/workflows/
git commit -m "ci(repo): complete workflow path filters"
```

---

### Task 12: Release trigger — dispatch-only final release

**Files:**
- Modify: `.github/workflows/release.yaml`

**Interfaces:**
- Consumes: nothing.
- Produces: pushes to `staging` cut rc prereleases; the final release is cut only by `workflow_dispatch` on `master` (deliberate operator act).

- [ ] **Step 1: Remove `[master]` from push branches**

`branches: [master,staging]` → `branches: [staging]`.

- [ ] **Step 2: Update the stale header comment**

The header's "push: [master] is gated: the first final release is a deliberate operator act — the operator enables the trigger once the first cycle is verified." paragraph (~lines 12–14) is stale — `[master]` leaves the push branches (Step 1), and the paragraph above it already describes the current truth: the `staging → master` promotion merge is followed by a `workflow_dispatch` on `master` to publish the final `X.Y.Z`. Delete the stale paragraph; keep the v0.0.0 baseline-tag prerequisite note.

- [ ] **Step 3: Validate + commit**

```bash
actionlint .github/workflows/release.yaml
git add .github/workflows/release.yaml
git commit -m "ci(repo): make the final release dispatch-only"
```

---

### Task 13: Remove the dependency-review job

**Files:**
- Modify: `.github/workflows/security.yaml`

**Interfaces:**
- Consumes: nothing.
- Produces: `security.yaml` = govulncheck + CodeQL only.

**Context:** the job failed on PR #2 (SonarSource actions are LGPL-3.0, denied by `deny-licenses`). Coverage analysis (spec, "Approaches considered"): govulncheck gates reachable Go vulnerabilities on every trigger; CodeQL covers SAST; Dependabot alerts (verified active) monitor the full go.mod graph continuously. The license check is deprecated upstream and the operator liberalized the GPL family. Removing the job leaves no gap.

- [ ] **Step 1: Delete the job + fix the header**

Remove the `dependency-review` job (lines ~81–108) from `security.yaml`. Update the header comment: line 1 "govulncheck, CodeQL, and dependency review" → "govulncheck and CodeQL"; line 4's "on the weekly schedule" is stale (no schedule trigger exists) → the scans run "on pushes, pull requests, and on demand".

- [ ] **Step 2: Validate + commit**

```bash
actionlint .github/workflows/security.yaml
git add .github/workflows/security.yaml
git commit -m "ci(repo): remove dependency review job" -m "govulncheck + CodeQL + Dependabot alerts cover the vulnerability axis; the license check is deprecated upstream and no longer needed."
```

---

### Task 14: Windows cross-compile check in CI

**Files:**
- Modify: `.github/workflows/ci.yaml` (`lint` job)

**Interfaces:**
- Consumes: Task 4's platform-split transports.
- Produces: a blocking check that the provider compiles for Windows (amd64 + arm64) on every CI trigger — the regression guard for the class of issue that blocked Windows (`Setsid`).

- [ ] **Step 1: Add the step to the lint job**

After the "Lint" step:

```yaml
      - name: Windows cross-compile check
        run: |
          for arch in amd64 arm64; do
            GOOS=windows GOARCH="$arch" go build ./...
            GOOS=windows GOARCH="$arch" go vet ./...
          done
```

(No Windows runner needed — cross-compilation catches the compile-level regressions; runtime Windows verification lives in the optional acc cells + the release artifact.)

- [ ] **Step 2: Validate + commit**

```bash
actionlint .github/workflows/ci.yaml
git add .github/workflows/ci.yaml
git commit -m "ci(repo): verify windows cross-compile in lint job"
```

---

### Task 15: Document Windows host support

**Files:**
- Modify: `templates/index.md.tmpl` (provider docs source)
- Modify: `docs/index.md` (regenerated — via `make docs`, never hand-edited)
- Modify: `README.md` if it lists supported platforms

**Interfaces:**
- Consumes: nothing.
- Produces: user-facing docs stating the supported host platforms.

- [ ] **Step 1: Add the platform note**

In `templates/index.md.tmpl`, add a short "Supported platforms" note: hosts macOS (Virtualization.framework or QEMU), Linux (QEMU), and Windows (QEMU; no WSL required; amd64 and arm64 artifacts) — Lima ≥ 2.3.0. Mirror the repo's existing doc tone. If `README.md` lists platforms, add Windows there too.

- [ ] **Step 2: Regenerate docs + verify**

```bash
make docs        # regenerates docs/index.md from the template
make docs-check  # PASS (docs match templates + schema)
```

- [ ] **Step 3: Commit**

```bash
git add templates/ docs/ README.md
git commit -m "docs(repo): document windows host support"
```

---

### Task 16: Registry-ready release configuration (Terraform + OpenTofu)

**Files:**
- Modify: `.goreleaser.yaml` (checksum naming, manifest asset, GPG signing, binary naming if the scaffolding differs)
- Modify: `.github/workflows/release.yaml` (GPG key import before semantic-release)

**Interfaces:**
- Consumes: nothing from Phases 1–2 (runs after Tasks 4 and 12, which edit the same files).
- Produces: registry-compatible signed releases — `terraform-provider-lima_{VERSION}_SHA256SUMS` (sha256, includes the manifest checksum), `terraform-provider-lima_{VERSION}_manifest.json` asset, `terraform-provider-lima_{VERSION}_SHA256SUMS.sig` (GPG binary signature).

**Context:** the release spec (2026-12-11) deferred registry publishing ("needs signed manifests + registry registration"); the operator ruled (2026-12-12) to make the first rc cycle registry-ready. The Terraform Registry requires: repo pattern `terraform-provider-{NAME}` (✓ already), public repo (✓), semver tags (✓ semantic-release), and **every release signed** — a `terraform-provider-{NAME}_{VERSION}_SHA256SUMS` file (sha256, covering every zip **and** the manifest), a `..._SHA256SUMS.sig` GPG **binary** (not ASCII-armored) signature, and the manifest renamed to `..._manifest.json` as a release asset. GPG keys: RSA or DSA — the registry rejects ECC defaults. The OpenTofu Registry indexes GitHub releases automatically after a one-time issue-form registration (namespace `motim-io/lima` — the release spec's `motim/lima` is stale); it has a separate signing-key submission flow. The canonical reference is the HashiCorp scaffolding: `hashicorp/terraform-provider-scaffolding-framework` `.goreleaser.yml` + `.github/workflows/release.yml` — follow its checksum/signs/release-extra_files config, its binary naming, and its GPG import step pattern.

**Operator prerequisites (checklist — the worker documents them in the report; the operator executes them; they gate the first registry-ingested release, not this task's completion):**
1. Generate a GPG keypair (RSA ≥ 4096 or DSA; export the ASCII-armored private key + the ASCII-armored public key).
2. Terraform Registry: sign in at registry.terraform.io → Publish > Provider → select `motim-io/terraform-provider-lima` (creates the release webhook); User Settings > Signing Keys → upload the public key.
3. OpenTofu Registry: submit the "Submit new Provider" issue form at `opentofu/registry` (GitHub issue-form UI only — CLI/API submissions are rejected); submit "Submit new Provider Signing Key" with the same public key.
4. Repo secrets: `GPG_PRIVATE_KEY` (ASCII-armored), `PASSPHRASE` (+ `GPG_FINGERPRINT` if the scaffolding pattern uses it).
5. Timing: the secrets must exist before the next release event (push to `staging` / dispatch on `master`). The release job fails loudly without them — intended: no silent unsigned releases.

- [ ] **Step 1: Fetch the scaffolding reference**

Fetch `hashicorp/terraform-provider-scaffolding-framework`'s `.goreleaser.yml` and `.github/workflows/release.yml` (raw.githubusercontent.com or the GitHub API). Extract: the `checksum` block (name_template, algorithm, extra_files), the `signs` block (args, env), the `release.extra_files` manifest rename, the `builds` binary naming, and the GPG import step + env wiring in the workflow. Compare each against the repo's current config; note every difference in the report.

- [ ] **Step 2: Apply the registry config to .goreleaser.yaml**

- `checksum`: `name_template: '{{ .ProjectName }}_{{ .Version }}_SHA256SUMS'`, `algorithm: sha256`, `extra_files` including `terraform-registry-manifest.json` (the manifest's checksum joins the file).
- `signs`: sign the checksums artifact with GPG per the scaffolding (binary signature, `--detach-sign`; fingerprint/passphrase via env).
- `release.extra_files`: upload `terraform-registry-manifest.json` renamed to `{{ .ProjectName }}_{{ .Version }}_manifest.json`.
- Binary naming: if the scaffolding names the in-archive binary `{{ .ProjectName }}_v{{ .Version }}` (the registry docs' contract), apply the same; otherwise keep `terraform-provider-lima` and note the difference.
- Grep the repo for consumers of the old `checksums.txt` name (`grep -rn "checksums.txt" --include="*.md" --include="Makefile" --include="*.sh" .`) — update any found; the registry contract replaces the old name.

- [ ] **Step 3: Wire the GPG import into release.yaml**

Add the scaffolding's GPG import step before the semantic-release step (import `GPG_PRIVATE_KEY`, export the fingerprint/passphrase env the signs block needs). Prefer raw `gpg --batch --import` over a third-party action; if the scaffolding uses an action, tag-pin it per the workflow convention. Update the workflow header comment if it describes the release assets.

- [ ] **Step 4: Verify**

```bash
# goreleaser locally for validation (brew install goreleaser; v2.x to match CI's
# goreleaser-action@v7 — note the exact version in the report)
goreleaser check    # config valid

# dry-run signing with a THROWAWAY key (never commit, never upload, delete after):
# gpg --batch --gen-key with a dummy identity → export fingerprint + passphrase env →
goreleaser release --snapshot --clean   # artifacts land in dist/
ls dist/   # expect: terraform-provider-lima_<ver>_SHA256SUMS, ..._manifest.json,
           # ..._SHA256SUMS.sig, and the six OS/arch zips (windows included after Task 4)
# verify the .sig is a GPG binary signature (file dist/*.sig → "PGP signed message",
# NOT ASCII armor); verify SHA256SUMS lists every zip + the manifest; verify the
# manifest asset content matches terraform-registry-manifest.json.
# Delete the throwaway keyring afterwards (gpg --batch --delete-key / --delete-secret-key).
actionlint .github/workflows/release.yaml
```

If the dry-run signing cannot run in this environment (no gpg, keyring issues), fall back to `goreleaser check` + a line-by-line comparison against the scaffolding, and report the gap as a concern — the first real release is the remaining verification.

- [ ] **Step 5: Commit (two commits)**

```bash
git add .goreleaser.yaml
git commit -m "build(repo): sign releases and emit registry asset names"

git add .github/workflows/release.yaml
git commit -m "ci(repo): import the gpg signing key in the release workflow"
```

- [ ] **Step 6: Report the operator checklist**

The report file carries the operator checklist (prerequisites above) verbatim + the scaffolding diff notes + the dry-run evidence. The controller tracks the operator actions in the ledger; this task is complete when the config, the workflow wiring, and the verification are done — registration is a separate operator act.

---

### Task 17: Final verification + post-merge dispatch loop

**Files:** none (verification only; fix commits go to the worktree branch or a follow-up worktree).

- [ ] **Step 1: Local gate**

```bash
actionlint .github/workflows/*.yaml
make lint
make test_unit
make test_acc     # macOS regression gate for Phases 1–2
make docs-check
```

- [ ] **Step 2: Merge + push + dispatch**

Finish the activity per AGENTS.md: merge the worktree branch into `dev` (`--no-ff` — multi-commit activity), push `dev`, then trigger `workflow_dispatch` on `dev` (`gh workflow run ci.yaml --ref dev`) — or wait for the operator's release PR.

- [ ] **Step 3: Verify the dispatch run**

- `acc` matrix: 4 blocking cells (macos/ubuntu × 2.3.0/2.3.1) green; 2 Windows cells optional — record what passed/failed (expect: version/disk/network may pass; VM tests fail environmentally; report to the operator).
- KVM probe output: if `no KVM` (TCG) and the suite times out, raise `-timeout` in the Makefile `test_acc` target or reconsider the runner class (spec, Risks).
- `sonarqube`: runs with unit-only coverage on the dispatch (acc artifacts present — dispatch runs acc); the scan succeeds and the coverage index reflects unit + acc.
- `dependency-review`: gone. `docs-check`: not run on dispatch (PR-only) — verified on the next release PR.

- [ ] **Step 4: Iterate on failures**

Any red blocking cell or sonarqube failure → fix in the worktree (if not yet removed) or a follow-up worktree per AGENTS.md, re-merge, re-dispatch. The Linux cells are the empirical proof of Phase 1 — expect at least one iteration (edit semantics, KVM/TCG timeouts).

---

## Out of scope (follow-ups)

- **Unit tests on Windows:** the fake-command infrastructure is shell-script-based (`#!/bin/sh`); reworking it (e.g., Go-built fake binaries) is a separate sub-project. Until then, Windows runtime verification = the optional acc cells + the release artifact.
- **SonarQube quality gate** (wait-for-gate): report-only first; the gate can be added later.
- **Windows VM-less acc job** (Q16 option C): deferred.
