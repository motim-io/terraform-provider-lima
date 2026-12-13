# CI Overhaul Revision Implementation Plan — sequential gating, coverage merge, unit fix, acc root-cause

> **For agentic workers:** REQUIRED SUB-SKILL: Use subagent-driven-development (recommended) or executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Close the CI overhaul in one loop: stand up a local `act` harness (via `limactl`) for fast workflow validation before any cloud dispatch, diagnose (and then fix or re-shape) the acc VM-boot failure on hosted runners, fix the Linux-only unit regression from the shim-dispatch work, make the Makefile the single command surface (inline scripts move to `scripts/`, every workflow `run:` invokes a Makefile target), consolidate tool sourcing (`mise.toml` as the single source for every workflow tool — no per-job allowlists, Brewfile reconciled, one composite setup action), make coverage a single merged profile, restructure the acc/compat/docs-check jobs around gating (cheap invariants block the expensive VM suite) + a strict sequential OS order, and establish a local Linux test path so the next merge is not macOS-only.

**Spec:** `docs/superpowers/specs/2026-12-13-ci-overhaul-revision-design.md`

**Relationship to `2026-12-12-ci-overhaul.md`:** Tasks 1–16 of that plan are merged and are **not** reopened. This plan only changes what the dispatch run `49113779390` proved wrong (the acc matrix assumption, the Linux unit regression) plus the operator's 2026-12-13 mandates (gating, compat consolidation, sequential OS order, coverage merge, Makefile revision, local multi-OS testing, investigate-first, tool sourcing consolidation, local act harness for fast workflow feedback).

## Global Constraints

- Conventional Commits (`type(scope): description`), English, no AI trailers.
- `mise.toml` is the single source of truth for toolchain versions; CI installs through mise.
- No validation removed; no `//nolint`; `.golangci.yaml` untouched. The `resolveBinaryTarget` name validation is a security control and stays.
- Workflow actions follow the repo convention: inline `uses:` in `ci.yaml` stay tag-pinned; the setup composite action and the SonarQube job's security-sensitive actions are SHA-pinned.
- **Tool sourcing:** `mise.toml` is the single source for every tool the workflows consume — full toolset on every job, no per-job allowlists; the Brewfile carries only bootstrap (mise), system tools mise cannot manage (qemu), and local conveniences (opentofu, cloc); setup is centralized in `.github/actions/setup`.
- Workflow-level `permissions` with per-job grants.
- Acceptance tests: cleanup in `defer`/`t.Cleanup` always; resource prefix `tf-lima-`.
- Execute in the dedicated Orca worktree; finish with worktree → `dev` merge → push → remove.
- **Task order matters:** Task 1 (act harness + acc investigation) runs first; its Part A stands up the local act harness that Tasks 6 and 8 reuse for local workflow validation, and its Part B findings gate the final acc-chain shape in Task 6. **Task 1 is a hard checkpoint:** after it completes (Part A act + Part B cloud), pause for operator discussion before Tasks 2–8 begin. Task 2 (local Linux path) precedes Task 3 (unit fix) so the fix is verified on Linux. Task 4 (Makefile) precedes Task 6 (CI consumes the Makefile targets). Task 5 (tool sourcing consolidation) precedes Tasks 6–7 (workflows consume the setup composite action and the full-toolset mise). Tasks 6 and 7 touch disjoint workflow files and can run in either order after Task 5. Task 8 (final verification) runs last, after all implementation tasks.

## Review Focus

- **The acc root cause is unknown.** Task 1 exists to find it. Do NOT freeze the acc-chain shape (Task 6) until Task 1 reports. If Task 1 shows hosted runners cannot boot Lima VMs, Task 6 pivots (see the decision gate in Task 1, Step 6).
- **Unit fix must not weaken security.** The `TestRunWithStdin*` tests change their fake-binary setup, not the `resolveBinaryTarget` validation. No exclusions, no disabled checks.
- **Coverage merge is verified, not assumed.** The `covdata textfmt` merge was validated on Go 1.27.5 (with and without `-race`); Task 4 re-verifies on this repo and keeps `.coverage.out` as the single artifact name/format.
- **Strict sequential order semantics.** Any failure in the chain (ubuntu OR windows) blocks the next OS. The builder must preserve this exactly; a lenient rule was explicitly rejected.
- **Log capture must survive test cleanup.** The acc tests delete their Lima home twice — the per-test `t.Cleanup(os.RemoveAll(home))` in `accHome()` and the TestMain sweep of `/tmp/lima-test-*`. An upload step running after `make test_acc` would find nothing. Task 1's keep-home gate (copy instance logs to a staging dir BEFORE the per-test cleanup, LIFO-ordered) is the fix; the upload glob is OS-portable via `${{ runner.temp }}`.
- **Windows is in the strict chain, but the current job calls it environmentally impossible.** The existing acc job marks Windows cells `experimental: true` ("hosted Windows runners lack nested virtualization"). The operator's mandate puts Windows in the blocking chain anyway. Task 1's diagnostic answers whether a Lima VM can boot on `windows-latest` (QEMU/TCG) and whether the make→bash recipe chain works there; the decision gate freezes the chain shape on that evidence. Do not freeze the Windows cell's role before Task 1 reports.
- **docs-check gates acc, on mise.** `acc` must `needs: [lint, unit, docs-check]` so a stale-docs failure never spends VM time; `docs-check` must move to `mise` (single toolchain source) and widen to PR + `workflow_dispatch`. `compat` stays at `needs: [lint, unit]` (it runs on dev pushes where docs-check is skipped) — do not conflate the two gates.
- **Local testing before merge.** Task 8's gate includes a Linux unit run (via Task 2's path), not just macOS.
- **Local act harness = fast feedback, not a cloud replacement.** Task 1 Part A provisions `act` inside a Lima VM (Docker + act + home mount) so the workflow's structure and cheap jobs (lint/unit/docs-check/compat) can be validated locally before any dispatch. The `acc` job cannot boot Lima VMs under act (nested virt on Apple Silicon) — that root-cause still needs the minimal cloud dispatch (Task 1 Part B). Tasks 6 and 8 reuse the harness to validate the redesigned workflow locally before dispatching.
- **Tool sourcing is consolidated, then adopted file-scoped.** Task 5 lands the consolidation (`mise.toml` gains jq+actionlint; Brewfile loses lima+jq; `.github/actions/setup` composite action). Task 6 owns the `ci.yaml`/`compat.yaml` conversions (all jobs on the composite action, no allowlists); Task 7 owns `security.yaml`/`release.yaml` (govulncheck, codeql, release Go). They touch disjoint files, so 6 and 7 can run in either order. The `release` job keeps `setup-node` — Node is deliberately not added to `mise.toml`. No job uses `MISE_ENABLE_TOOLS` anymore — the full toolset installs everywhere and one cache scope serves all jobs on the same OS.
- **Makefile refactoring preserves behavior.** Task 4 moves the inline multi-line scripts to `scripts/` without changing exit codes or output — each moved target is verified (`make lint`, `make docs-check`, `make clean_lima`, …). After Tasks 4–7, every workflow `run:` for a project command invokes a Makefile target; no raw project shell remains. GitHub `uses:` actions stay actions.

---

## Task 1: Local act harness (via limactl) + acc root-cause diagnosis

**Goal:** (a) stand up a local `act` harness via `limactl` so the workflow can be validated locally with fast feedback — before spending cloud dispatches; and (b) determine why Lima VMs fail to boot (`StartInstance … Exiting:true`) on GitHub-hosted macOS and ubuntu runners while passing on a real local macOS host, and whether the Windows cells are viable at all — can a Lima VM boot on `windows-latest` (QEMU/TCG, no nested virtualization), and does the make→bash recipe chain work on Windows runners. This is the operator's chosen first step (A); its findings freeze the Task 6 acc-chain shape.

**Verified environment facts (2026-12-13):**
- `act` is a mise tool (0.2.99) and ships an `act_Linux_arm64` release binary — it runs inside the Lima aarch64 VM.
- The Lima `default` instance (aarch64, Ubuntu 26.04, `vz`) mounts the host home (`mounts: - location: "~"`), so the repo under `~/orca/workspaces/…` is reachable inside the VM.
- No Docker/colima on the macOS host — Docker must be installed INSIDE the Lima VM.
- **Hard limit (operator decision 2026-12-13, "act local + dispatch mínimo só pros logs do acc"):** act runs each job in a container; the `acc` job's `limactl start` would need nested virtualization inside the vz-backed Lima VM, which Apple Silicon does not support. act therefore validates workflow structure + the cheap jobs (lint/unit/docs-check/compat) but CANNOT boot Lima VMs. The acc root-cause still needs the runner logs (`ha.stderr.log`) from a minimal cloud dispatch.

**Files:**
- Create: `scripts/ci/act-harness.sh` (provisions the Lima VM with Docker + act and runs the workflow; reusable by Tasks 6 and 8) — or an equivalent Makefile target.
- Modify: `.github/workflows/ci.yaml` (`acc` job — keep-home env, log-capture step, Windows tooling probe; temporary diagnostic shape)
- Modify: `internal/lima/acc_helpers_test.go` (keep-home gate: copy instance logs to a staging dir before the per-test cleanup; permanent — a small, tested debug affordance)
- Create (not committed): a diagnostic findings note under `.superpowers/sdd/` or the worktree, reported to the operator.

**Interfaces:**
- Consumes: the Lima `default` instance; the existing acc job; the acc test helpers (`accHome`, TestMain sweep).
- Produces: (a) a local act harness for fast workflow validation; (b) an artifact containing the Lima per-instance logs (`ha.stderr.log` and siblings) from a failing cloud run, on every OS cell; (c) a root-cause finding + a Windows-viability finding + a recommendation for the Task 6 acc-chain shape.

**Part A — Local act harness (fast feedback, no cloud)**

- [ ] **Step 1: Provision the act harness inside a Lima VM**

Spin up a Lima VM and install Docker + act inside it, then confirm the repo is reachable. Concretely (the implementer verifies each step on the actual VM):
1. `limactl start default` (or create a dedicated `act-runner` instance). The `default` instance is aarch64 Ubuntu 26.04 with `vz`.
2. Inside the VM, install Docker: `apt-get update && apt-get install -y docker.io` (or `curl -fsSL https://get.docker.com | sh`), then `systemctl enable --now docker`. Confirm `docker info` works.
3. Inside the VM, install act: download `act_Linux_arm64.tar.gz` from the latest `nektos/act` release (or `mise use act` if mise is present in the VM), extract, and put `act` on PATH. Confirm `act --version`.
4. Confirm the repo is visible inside the VM through the home mount (`~/orca/workspaces/…`). If the mount is read-only and act needs to write, remount writable (`limactl start --mount "~:w" …` or edit the instance config) or copy the worktree into the VM.
5. Deliverable: a repeatable provisioning script `scripts/ci/act-harness.sh` (or a Makefile target) that rebuilds the harness from scratch, so Tasks 6/8 can rely on it. Record the VM name, act version, Docker version, and repo path in the findings note.

- [ ] **Step 2: Baseline local validation of the current workflow**

Run the current `ci.yaml` through act inside the VM (`act -W .github/workflows/ci.yaml` or per-job) and record what passes/fails:
- **Structure:** act parses the YAML, resolves the job graph (`needs`/gating), expands the matrix, and resolves actions — including local composite actions (`./.github/actions/…`). This catches wiring errors without a cloud run.
- **Cheap jobs:** run `lint`, `unit`, `docs-check`, `compat` — they need only Go and should pass in act containers (Go via the workflow's setup steps). Iterate locally until they pass; this is the fast-feedback loop before any dispatch.
- **acc:** it will NOT boot Lima VMs (nested virt) — confirm it fails at the VM-boot step and treat that as the expected environmental limit, NOT a workflow defect.
- **sonarqube/release:** need secrets that don't exist locally — skip them or pass dummy values; they are release-gated anyway.

Record the baseline results in the findings note. This both validates the current workflow and proves the harness works before Tasks 6/8 depend on it.

**Part B — acc root-cause diagnosis (requires runner logs)**

- [ ] **Step 3: Add the keep-home log gate and the capture step**

The acc tests delete their Lima home twice: the per-test `t.Cleanup(os.RemoveAll(home))` in `accHome()` (acc_helpers_test.go) and the TestMain sweep of `/tmp/lima-test-*` (testmain_test.go). An upload step running after `make test_acc` would therefore find nothing. Fix it at the source:

1. **Keep-home gate in `accHome()`** — when `TF_ACC_KEEP_HOME=1`, register an additional `t.Cleanup` that copies the instance logs (`ha.stderr.log`, `ha.stdout.log` under `<home>/<instance>/`) to a staging dir `filepath.Join(os.TempDir(), "lima-logs-staging")`, preserving relative paths (include the home dir name to avoid collisions between parallel tests). `t.Cleanup` runs LIFO: register the copy AFTER the existing `RemoveAll` cleanup so the copy runs first, while the home is still present. The TestMain sweep needs NO change — the per-test copy already ran during the suite. The gate stays permanently (documented in the helper's comment); it is inert unless the env var is set.
2. **Diagnostic env + upload step in the acc job** — set `TF_ACC_KEEP_HOME: "1"` at the acc job level (diagnostic shape only) and add:

```yaml
      - name: Upload Lima logs (diagnostic)
        if: always()
        uses: actions/upload-artifact@v7
        with:
          name: lima-logs-${{ matrix.os }}-lima-${{ matrix.lima }}
          path: ${{ runner.temp }}/lima-logs-staging/**/*.log
          if-no-files-found: warn
          retention-days: 7
```

`${{ runner.temp }}` is `/tmp` on macOS/Linux and the per-user temp dir on Windows — matching `accHome()`'s per-OS base — so one OS-portable glob covers every cell.

3. **Windows tooling probe** — add a step to the acc job gated on `runner.os == 'Windows'` (before the test step) that answers the Task 6 questions empirically: `make --version`, `bash --version`, `jq --version`, and a recipe-chain dry run proving make can execute a bash recipe (a scratch makefile with `SHELL := bash` and an `@echo` recipe, run via `make -f`). Record the outputs in the findings note. (Known facts to confirm on the actual runner: jq 1.8.2 and GNU Make via MinGW-w64 are preinstalled on `windows-latest`; bash 5.3 via Git for Windows. The open question is whether `bash` is resolvable from make's recipe shell — GNU make on Windows defaults recipes to cmd.exe, where `TF_TEST_TARGET=acc go test …`, `rm -rf`, and the jq/xargs pipelines all fail.)

- [ ] **Step 4: Minimal cloud dispatch to capture the acc logs**

Local act already validated the workflow structure and the cheap jobs (Part A). The one thing act cannot produce is the Lima boot logs. Trigger a single minimal dispatch: `gh workflow run ci.yaml --ref dev` (or dispatch on the revision branch once merged). Wait for the acc cells to fail. Keep this dispatch minimal — its only purpose is to produce the `ha.stderr.log` artifact.

- [ ] **Step 5: Download and analyze the logs**

`gh run download <run> --pattern 'lima-logs-*'`. Read `ha.stderr.log` for the boot failure. Correlate across the macOS and ubuntu cells. Determine the cause (candidates: VZ unavailable/nested on macOS runners; QEMU/TCG constraint or missing accelerator on ubuntu; cloud-init/image issue; resource limit; Lima config incompatibility). From the Windows cells: did a VM boot attempt even happen (logs present) or did the cell die earlier (tooling/lima install)? Combine with the tooling probe outputs to answer the Windows-viability question.

- [ ] **Step 6: Decision gate — report to the operator**

Report the root cause, the Windows-viability finding, and one of:
- **Fixable in the acc job/config** → proceed to Task 6 with the strict ubuntu → windows → macOS chain, applying the fix.
- **Windows cannot boot Lima VMs on hosted runners** (environmental constant) → the strict chain can never pass as mandated; the operator decides the Windows cell's role (compile-only cell, Windows out of the chain, or self-hosted) before Task 6.
- **Hosted runners cannot boot Lima VMs (any OS)** → the acc matrix cannot be a hosted-runner gate; pivot options (self-hosted runner, VM-less acc subset, or drop acc from the hosted gate) go back to the operator before Task 6.

Do not proceed to Task 6's acc-chain finalization until this gate is resolved.

**This is a hard checkpoint (operator directive 2026-12-13):** once Task 1 is complete — both the Part A act-harness validation results and the Part B cloud acc findings — report back to the operator and pause for discussion before starting Tasks 2–8. No further task begins until the operator confirms the direction.

- [ ] **Step 7: Commit (keep-home gate stays; workflow shape is a keep/revert decision)**

Two separate decisions:
- **Keep-home gate (`acc_helpers_test.go`)** — keep permanently (small, tested, inert without `TF_ACC_KEEP_HOME`):
```bash
git add internal/lima/acc_helpers_test.go
git commit -m "test(lima): add TF_ACC_KEEP_HOME gate copying instance logs before cleanup"
```
- **Workflow diagnostic shape (keep-home env, upload step, Windows probe)** — keep only if the operator wants permanent failure-log capture at the decision gate; otherwise revert to the pre-diagnostic shape.

---

## Task 2: Local Linux unit-test path

**Goal:** a cheap, reproducible local way to run the unit suite on Linux, so OS-specific unit regressions are caught before merge (the gap that let the coreutils-symlink bug through).

**Files:**
- Create: `scripts/test-unit-linux.sh` (or a Makefile target) — the harness.
- Modify: `Makefile` (expose the target, e.g. `make test_unit_linux`).

**Interfaces:**
- Consumes: the repo source; a Linux runtime available on the macOS host (Lima VM or container — builder picks the cheaper/more reproducible).
- Produces: `make test_unit_linux` runs `TF_TEST_TARGET=unit go test ./internal/...` on Linux and exits non-zero on failure.

**Design notes (builder's call, per the spec):**
- Prefer the option with the smallest footprint and least drift from CI. A Lima Linux VM mirrors the CI ubuntu cell most closely; a container (Docker/`golang` image) is lighter but diverges from the mise/Lima toolchain. Pick one and document why.
- **The image must reproduce the regression class.** The CI failure came from `ubuntu-latest` (now 26.04), whose `/usr/bin/{echo,cat}` are symlinks into a cargo-built coreutils. An older image (e.g. 24.04 with regular-file GNU coreutils) would NOT reproduce it. Step 2 is the empirical check: the harness is only valid if it FAILS on the three `TestRunWithStdin*` tests pre-Task-3. If it passes, the image/runtime choice is wrong — fix the choice, not the test.
- The harness must install/pin Go consistently with `mise.toml` (or use the CI's approach) so the Linux run is representative.
- It runs the UNIT suite only (fake-based, no VM) — the acc suite cannot run nested (spec, "Local multi-OS testing").

- [ ] **Step 1: Implement the harness**

Create the script/target. It must: set up the Linux runtime, run `TF_TEST_TARGET=unit go test -race ./internal/...`, propagate the exit code.

- [ ] **Step 2: Verify it catches the regression**

Run `make test_unit_linux` on the CURRENT tree (before Task 3). Expected: FAIL on `TestRunWithStdin`, `TestRunWithStdin_StdinContent`, `TestRunWithStdin_WithHome` (the coreutils-symlink regression). This proves the harness detects the bug class.

- [ ] **Step 3: Commit**

```bash
git add scripts/ Makefile
git commit -m "ci(repo): add local linux unit-test harness"
```

---

## Task 3: Fix the Linux unit regression (shim-dispatch name validation)

**Goal:** make `TestRunWithStdin*` pass on Linux without weakening `resolveBinaryTarget`.

**Files:**
- Modify: `internal/lima/limactl_test.go` (the four `TestRunWithStdin*` tests that exec a host binary).

**Interfaces:**
- Consumes: `resolveBinaryTarget` (unchanged); `helpers.CreateFakeScriptCommand` / `helpers.CreateFakeCommandWithExit` (existing).
- Produces: the four tests use a fake `limactl` script instead of host `echo`/`cat`/`false`. A fake script is a REGULAR file: `resolveBinaryTarget` returns early for regular files without the symlink name validation, so the pattern is portable to every OS.

**Context:** the tests set `Path: "echo"` / `Path: "cat"` / `Path: "false"`. On Linux those resolve (via symlink) to a cargo-built coreutils (`/usr/lib/cargo/bin/coreutils/…`), whose basename is not `limactl`, so `finalizeResolvedTarget` rejects them. Three tests fail outright; `TestRunWithStdin_Error` (Path `false`) passes by accident — it expects an error and gets one, possibly from the validation rather than the binary's exit code. Scope: convert all four host-binary tests (echo ×2, cat, false) to the fake pattern for consistency; LEAVE `TestRunWithStdin_NonExistentBinary` and `TestRunWithStdin_AbsolutePathNotFound` unchanged — they exercise intentionally missing binaries (LookPath failure, OS-independent) and assert the "limactl binary not found" error shape. The fix aligns the tests — it does NOT touch the validation.

- [ ] **Step 1: Confirm the failure on Linux**

`make test_unit_linux` → the three failing tests FAIL (`_Error` passes by accident — see Context; regression reproduced, also done in Task 2 Step 2).

- [ ] **Step 2: Rewrite the four host-binary tests to the fake-`limactl` pattern**

Replace the `echo`/`cat`/`false` `Path` with a fake `limactl` script preserving each test's intent: stdin passthrough (`TestRunWithStdin`), stdin content echo (`_StdinContent` — the fake cats its stdin), home/env handling (`_WithHome`), non-zero exit (`_Error` — use `helpers.CreateFakeCommandWithExit` so the failure comes from the binary's exit code, not the validation). `helpers.CreateFakeScriptCommand(t, tmpDir, "limactl", script)` for the rest. Keep every existing assertion.

- [ ] **Step 3: Verify on both OSes**

```bash
make test_unit_linux   # PASS (the regression is gone)
make test_unit         # PASS (macOS, no regression)
make lint              # PASS
```

- [ ] **Step 4: Commit**

```bash
git add internal/lima/limactl_test.go
git commit -m "test(lima): use a fake limactl binary in RunWithStdin tests"
```

---

## Task 4: Makefile refactoring — extract inline scripts, revise coverage, add CI command targets

**Goal:** make the Makefile the single command surface. Three parts: (A) move every inline multi-line shell script out of the Makefile into `scripts/*.sh`; (B) revise coverage to binary + merge (one `.coverage.out`); (C) add the Makefile targets the workflows will invoke (cross-compile, lint-config, acc environment prep, release). Operator directive 2026-12-13 ("Tudo via Makefile").

**Files:**
- Modify: `Makefile` (all parts).
- Create: `scripts/lint.sh`, `scripts/docs-check.sh`, `scripts/compat-update.sh`, `scripts/version-sync-go.sh`, `scripts/version-sync-lima.sh`, `scripts/version-sync-submodules.sh`, `scripts/clean-lima.sh`, `scripts/inspect.sh`, `scripts/cloc.sh`, `scripts/ci/cross-compile.sh`, `scripts/ci/acc-env.sh`, `scripts/ci/coverage-merge.sh`.

**Interfaces:**
- Consumes: Go 1.27.5 `go tool covdata`; the existing `scripts/compat.sh` convention.
- Produces: a Makefile whose targets delegate to `scripts/`; binary+merge coverage; the new CI command targets Tasks 5/6 wire into the workflows.

### Part A — extract inline scripts to `scripts/`

**Extraction criterion (exact):** a recipe moves to a script when it contains shell logic — conditionals, loops, variables, or multi-stage pipelines. Recipes that are a single command or a short fixed sequence of commands with no shell logic stay inline — including the multi-command ones (`fix` = 3 commands, `docs` = 2, `update-mise` = 2, `install` = 2, `clean_coverage` = fixed `rm` sequence). Moved targets become a thin `@bash scripts/<x>.sh` call.

| Makefile target | New script |
|---|---|
| `lint` (gofmt check) | `scripts/lint.sh` |
| `docs-check` | `scripts/docs-check.sh` |
| `compat-update` | `scripts/compat-update.sh` |
| `version-sync-go` | `scripts/version-sync-go.sh` |
| `version-sync-lima` | `scripts/version-sync-lima.sh` |
| `version-sync-submodules` | `scripts/version-sync-submodules.sh` |
| `clean_lima` | `scripts/clean-lima.sh` |
| `inspect_instance`/`inspect_disk`/`inspect_network` | `scripts/inspect.sh` |
| `cloc` | `scripts/cloc.sh` |

Behavior must be preserved exactly (same exit codes, same output). Verify each moved target still works (`make lint`, `make docs-check`, `make clean_lima`, etc.).

### Part B — coverage revision (binary + merge)

**Target shape (verified mechanism — dir must pre-exist; flags order matters):**

```makefile
COVERAGE_DIR := .coverage

.PHONY: test_unit
test_unit: clean_coverage
	@mkdir -p $(COVERAGE_DIR)/unit
	TF_TEST_TARGET=unit go test -race -cover ./internal/... -v -args -test.gocoverdir=$(CURDIR)/$(COVERAGE_DIR)/unit

.PHONY: test_acc
test_acc: clean_coverage clean_lima
	@mkdir -p $(COVERAGE_DIR)/acc
	TF_TEST_TARGET=acc go test -race -cover ./internal/... -v -failfast -timeout 10m -args -test.gocoverdir=$(CURDIR)/$(COVERAGE_DIR)/acc

.PHONY: coverage_merge
coverage_merge:
	@bash scripts/ci/coverage-merge.sh

.PHONY: test
test: clean_coverage clean_lima
	@mkdir -p $(COVERAGE_DIR)/all
	go test -race -cover ./internal/... -v -failfast -timeout 10m -args -test.gocoverdir=$(CURDIR)/$(COVERAGE_DIR)/all
	go tool covdata textfmt -i=$(CURDIR)/$(COVERAGE_DIR)/all -o .coverage.out

.PHONY: coverage_view
coverage_view:
	go tool cover -html=.coverage.out

.PHONY: clean_coverage
clean_coverage:
	rm -rf $(COVERAGE_DIR)
	rm -rf *.out
	rm -fr coverage_*
	rm -fr coverage.*
	rm -fr .*.out
```

Two additions to the shape above:

1. **`SHELL := bash` at the top of the Makefile** (with a comment). The Windows acc cell runs these recipes, and GNU make on Windows defaults recipes to cmd.exe, where `TF_TEST_TARGET=acc go test …`, `rm -rf`, and the jq/xargs pipelines all fail. bash is guaranteed on macOS/Linux runners and on Windows runners via Git for Windows (the current Windows cell already runs under `shell: bash`); Task 1's probe verifies the make→bash recipe chain on `windows-latest` before Task 6 relies on it. All existing recipes are POSIX-sh compatible, so bash runs them unchanged.
2. **`scripts/ci/coverage-merge.sh`** globs `$(COVERAGE_DIR)/*/` (comma-joined) and merges into `.coverage.out` via `go tool covdata textfmt`. The glob works both locally (`.coverage/unit`, `.coverage/acc`) and in the SonarQube job (downloaded `unit` + `acc-<os>` dirs), so one target serves both.

### Part C — CI command targets

Add the Makefile targets the workflows will invoke (Tasks 5/6 wire them in). Multi-step or OS-dependent logic delegates to a `scripts/ci/` script; single commands stay inline in the Makefile:

| Makefile target | Delegates to | Replaces (workflow `run:`) |
|---|---|---|
| `cross-compile` | `scripts/ci/cross-compile.sh` | the Windows `for arch in amd64 arm64` build/vet loop (ci `lint`) |
| `lint-config` | inline (`golangci-lint config verify`) | `golangci-lint config verify` (ci `lint`) |
| `lint-actions` | inline (`actionlint .github/workflows/*.yaml`) | the plan's workflow-validation step (ci `lint`) |
| `ci-acc-env` | `scripts/ci/acc-env.sh` | `mise install lima@…`, `brew`/`apt` install qemu, KVM probe, tool assurance (ci `acc`) |
| `coverage-merge` | `scripts/ci/coverage-merge.sh` | the SonarQube merge (ci `sonarqube`; target defined in Part B) |
| `release` | inline (`npx … semantic-release`) | `npx -y -p semantic-release …` (release) |

The `ci-acc-env` script handles OS detection (macOS `brew` vs Linux `apt`) and takes the lima version as an argument. It also **assures the tools the acc recipes need that mise does not provide, per OS**: `make` (preinstalled on `windows-latest` via MinGW-w64, but the script checks and installs via `choco` when missing, so runner-image drift cannot break the chain), and — on Windows — that `bash` is resolvable from make's recipe shell (Task 1's probe verifies; if not, the script exports the Git-for-Windows bin dir onto `GITHUB_PATH`). `jq` needs no assurance: it is a `mise.toml` tool (Task 5), so the mise shim provides it inside `mise x` on every OS. `release` runs the semantic-release invocation; the workflow step still supplies `GITHUB_TOKEN` / `GPG_FINGERPRINT` env. **Note:** `make release` requires Node (`npx`) — CI provides it via `setup-node`; a local invocation needs Node installed (document in the target's help text).

- [ ] **Step 1: Part A — extract the inline scripts**

Create the `scripts/*.sh` files, rewire the Makefile targets to call them, and verify each still works (`make lint`, `make docs-check`, `make clean_lima`, `make inspect`, `make cloc`, `make compat-update`, `make version-sync-go`).

- [ ] **Step 2: Part B — apply the coverage changes**

Apply the Part B target shape above.

- [ ] **Step 3: Part C — add the CI command targets**

Add the Part C targets and their `scripts/ci/` scripts. Update the AGENTS.md Commands section with the new/changed targets (`test_unit_linux`, `lint-actions`, `coverage_merge`, `cross-compile`, `ci-acc-env`, `release`) so the documented surface matches the Makefile.

- [ ] **Step 4: Verify the merge produces a valid single profile**

```bash
make test_unit && make test_acc && make coverage_merge
go tool cover -func=.coverage.out | tail -1   # total line present
head -1 .coverage.out                          # single "mode:" line
```

- [ ] **Step 5: Verify `make test` still yields the combined profile**

```bash
make test
go tool cover -func=.coverage.out | tail -1
```

- [ ] **Step 6: Commit (per concern)**

```bash
git add Makefile scripts/ AGENTS.md
git commit -m "build(make): extract inline scripts to scripts/ and add CI command targets"
git commit -m "build(make): collect binary coverage and merge into one profile"
```

(Split per part if cleaner: script extraction, coverage, CI targets. Keep each commit's scope `make`.)

---

## Task 5: Tool sourcing consolidation — mise.toml single source, Brewfile reconciliation, setup composite action

**Goal:** make `mise.toml` the single source for every tool the workflows consume, remove the per-job `MISE_ENABLE_TOOLS` allowlists, reconcile the `mise.toml` × Brewfile overlap, and centralize the repeated checkout+mise setup in one composite action. Operator decisions 2026-12-13 (all three approved).

**Files:**
- Modify: `mise.toml` (add `jq = "1.8.2"`, `actionlint = "1.7.12"`).
- Modify: `Brewfile` (remove `lima` and `jq`; header comment documents the split rule).
- Create: `.github/actions/setup/action.yml` (composite: checkout + jdx/mise-action, SHA-pinned).
- Modify: `AGENTS.md` (tool sourcing rule next to the existing mise.toml paragraph).

**Interfaces:**
- Consumes: mise core tools (verified: jq 1.8.2 and actionlint 1.7.12 available; actionlint passes on every current workflow; qemu is NOT a mise tool — it stays brew/apt).
- Produces: `.github/actions/setup` used by every workflow job in Tasks 6–7; one shared mise cache scope per OS; a Brewfile with no tool that `mise.toml` also pins.

**Design (verified facts):**
- **No allowlists.** Every job installs the full toolset (go, golangci-lint, govulncheck, lima, jq, actionlint). Identical toolsets produce identical default cache keys (prefix + platform + mise.toml file hash), so all jobs on the same OS share one cache entry — install once, restore everywhere ("snapshot" semantics; hosted runners have no VM snapshots). This removes the per-job `MISE_ENABLE_TOOLS` env + `cache_key_prefix` bookkeeping and the known footgun (mise #16069: allowlists make `install`/`reshim` delete other tools' shims).
- **Composite action** `.github/actions/setup/action.yml`: `actions/checkout` + `jdx/mise-action`, both SHA-pinned inside the composite (one file to bump; security-consistent for the SonarQube consumer). Inputs: `fetch-depth` (default 1) and `persist-credentials` (default true) — the sonarqube job passes `fetch-depth: 0` and `persist-credentials: false`. SHAs to verify at implementation: checkout v7.0.1 `3d3c42e5aac5ba805825da76410c181273ba90b1`; jdx/mise-action v5 `138657d3802327733c2c415677eb495ff96a46ca`. No `cache_key_prefix` (default shared scope).
- **Brewfile split rule** (header comment): `mise.toml` = pinned tools the repo workflow consumes (CI + local dev); Brewfile = bootstrap (mise), system-level tools mise cannot manage (qemu), local conveniences (opentofu for manual testing, cloc for stats). No tool appears in both. Note for existing installs: `brew bundle cleanup` removes the dropped lima/jq; the mise shims take precedence on PATH anyway.
- **jq via mise:** the Windows acc cells get jq from the mise shim inside `mise x` (1.8.2 — the same version preinstalled on `windows-latest`), so `ci-acc-env` no longer assures jq (Task 4 Part C updated accordingly).
- **sonarqube gets Go:** the job runs `make coverage_merge` (`go tool covdata`) — the composite action's mise Go covers it (gap in the previous plan shape).

- [ ] **Step 1: mise.toml + Brewfile**

Add `jq = "1.8.2"` and `actionlint = "1.7.12"` to `mise.toml`; remove `brew "lima"` and `brew "jq"` from the Brewfile; write the split-rule header. Verify: `mise install` succeeds; `mise which jq` and `mise which actionlint` resolve; `actionlint .github/workflows/*.yaml` still passes; `grep -c lima Brewfile` → 0.

- [ ] **Step 2: Composite action**

Create `.github/actions/setup/action.yml` per the design above. Verify: `actionlint` passes on the action file; a scratch workflow (not committed) using `- uses: ./.github/actions/setup` with `fetch-depth: 0` / `persist-credentials: false` passes actionlint.

- [ ] **Step 3: AGENTS.md**

Document the tool sourcing rule next to the existing "Toolchain versions ... pinned in mise.toml" paragraph: mise.toml = single source for workflow tools; Brewfile = bootstrap + system + local only; setup via `.github/actions/setup`.

- [ ] **Step 4: Commit**

```bash
git add mise.toml Brewfile .github/actions/ AGENTS.md
git commit -m "build(repo): consolidate tool sourcing in mise.toml with a setup composite action"
```

---

## Task 6: CI redesign — gating, composite setup (no allowlists), compat consolidation, sequential acc, coverage merge

**Goal:** restructure the workflows per the operator's mandates. **Blocked until Task 1's decision gate resolves the acc-chain shape, Task 4 lands the Makefile targets, and Task 5 lands the setup composite action.**

**Files:**
- Modify: `.github/workflows/ci.yaml` (`lint`, `unit`, `acc`, `docs-check`, `sonarqube`, add `compat` validate job).
- Modify: `.github/workflows/compat.yaml` (remove the `validate` job it consolidates into `ci.yaml`).

**Interfaces:**
- Consumes: Task 4 Makefile targets (`lint-config`, `cross-compile`, `lint-actions`, `ci-acc-env`, `compat`, `test_acc`, `coverage_merge`); Task 5's `.github/actions/setup` composite; Task 1's acc-chain decision.
- Produces: gated, sequentially-ordered acc; a `docs-check` cheap gate on the composite setup; consolidated compat; SonarQube on one merged coverage file; every `run:` command backed by a Makefile target; every job on the composite setup with no per-job allowlists.

- [ ] **Step 1: Gating**

Add `needs: [lint, unit, docs-check]` to the `acc` job and `needs: [lint, unit]` to the consolidated `compat` job (preserve their existing `if:` triggers; gating stacks on top). The asymmetry is deliberate: `compat` runs on `dev` pushes where `docs-check` is skipped, so it cannot depend on `docs-check`; `acc` runs only on PR/dispatch where `docs-check` also runs.

- [ ] **Step 2: composite setup in ci.yaml (all jobs; no allowlists)**

Replace every job's inline `actions/checkout` + `jdx/mise-action`/`actions/setup-go` pair with `- uses: ./.github/actions/setup` (Task 5's composite):
- `lint` and `acc`: drop the per-job `MISE_ENABLE_TOOLS` env and `cache_key_prefix` (the composite installs the full toolset; one shared cache scope per OS). The acc job keeps its per-cell `mise install "lima@…"` + `mise x "lima@…"` version pinning (a runtime override, not an allowlist).
- `unit` and `docs-check`: replace `actions/setup-go` with the composite. `docs-check` also widens its trigger from `if: github.event_name == 'pull_request'` to `pull_request || workflow_dispatch`, so the dispatch run keeps a complete gate — otherwise a skipped `docs-check` need would skip `acc` by default. Operator decision 2026-12-13 ("docs-check também em dispatch").
- `sonarqube`: replace the inline checkout with the composite, passing `fetch-depth: 0` and `persist-credentials: false` (the composite's inputs exist for exactly this). The job gains the mise Go it needs for `make coverage_merge` (Step 6). Its SHA-pinned download/scan actions stay inline.

- [ ] **Step 3: base lint job `run:` commands on Makefile targets**

Replace the `lint` job's raw shell with the Task 4 Makefile targets:
- `golangci-lint config verify` → `make lint-config`.
- the Windows cross-compile `for arch in amd64 arm64` build/vet loop → `make cross-compile`.
- add `make lint-actions` (actionlint over all workflows) as a new step. actionlint is a `mise.toml` tool since Task 5 (the full toolset installs it) — no allowlist change needed.

- [ ] **Step 4: Consolidate compat into ci.yaml**

Move the compat `validate` job from `compat.yaml` into `ci.yaml` as a job (e.g. `compat`), gated behind `lint` + `unit`. Keep its trigger semantics. When moving it, switch its setup to the composite action (`.github/actions/setup` — the full toolset covers the `make build` it runs) and replace its `bash scripts/compat.sh` `run:` with `make compat`.

**Align the workflow-level `paths:` filters:** `compat.yaml` triggers on `**.tf` and `scripts/**`, which `ci.yaml` does not list. After the move, the consolidated job inherits `ci.yaml`'s filters — add `**.tf` and `scripts/**` to both the `push` and `pull_request` path lists, or `.tf`-only / `scripts`-only changes would silently stop triggering compat. (The `.github/workflows/compat.yaml` path entry becomes moot once the file is deleted; `ci.yaml` is already in the lists.)

Remove the job from `compat.yaml` (delete the file if it becomes empty). Run `make lint-actions` on the result.

- [ ] **Step 5: Sequential acc chain (strict fail-fast) + Makefile-based commands**

Replace the parallel matrix with a strict sequential chain ubuntu → windows → macOS. Express it as chained jobs (e.g. `acc_ubuntu` → `acc_windows` → `acc_macos`, each `needs:` the previous and running only if it succeeded) OR a single job with ordered steps — builder's choice, preserving: **any failure stops the chain; macOS runs only if ubuntu AND windows passed.** Drop the `experimental` matrix dimension and the `continue-on-error` clause — the strict chain replaces the old "Windows is best-effort" treatment (Task 1's decision gate governs whether Windows stays in the chain at all). Apply whatever Task 1's decision gate produced (the matrix shape, any acc fix, the log-capture step).

Base the acc `run:` commands on Makefile targets: environment prep (`mise install lima@…`, `brew`/`apt` install qemu, KVM probe, tool assurance) → `make ci-acc-env`; the test run → `make test_acc` (the Windows cell's raw `go test` becomes `make test_acc` too, under `shell: bash`). The Windows recipe chain (`TF_TEST_TARGET=acc go test …`, `rm -rf`, jq/xargs) relies on Task 4's `SHELL := bash` and Task 1's probe — both must be green before this step lands. **Preserve the per-cell lima version pinning** — each cell must still run against its matrix lima version (the current `mise x "lima@…"` mechanism, or an equivalent Makefile parameterization such as a `LIMA_VERSION` variable). Do not let the conversion silently fall back to the default `mise.toml` lima for every cell.

- [ ] **Step 6: Coverage merge in the SonarQube job**

Change the `unit` and `acc` jobs to upload the `.coverage/<target>` DIRECTORIES (binary coverage) instead of a single `.coverage.out`: `coverage-unit` (from `.coverage/unit`) and, per OS cell that runs, `coverage-acc-<os>` (from `.coverage/acc`). In the `sonarqube` job, download them into `.coverage/unit` and `.coverage/acc-<os>`, run `make coverage_merge` (the Task 4 script globs `.coverage/*/`; the Go it needs comes from the composite setup — Step 2), and set a single report path:

```yaml
            -Dsonar.go.coverage.reportPaths=.coverage.out
```

Remove the old `coverage-acc/*/.coverage.out` multi-path glob. Update the job's `needs:` to the new acc job names (if the chain is expressed as chained jobs, list the terminal job or all three — the existing `always()` + `needs.unit.result` pattern must still work when intermediate chain jobs are skipped).

- [ ] **Step 7: Validate + commit**

```bash
make lint-actions
git add .github/workflows/
git commit -m "ci(repo): gate and sequence acc, consolidate compat, merge coverage"
```

(Split into per-concern commits if cleaner: gating+docs-check, lint/compat Makefile commands, sequential acc, coverage merge.)

---

## Task 7: mise adoption in security.yaml + release.yaml

**Goal:** finish the repo-wide mise adoption in the two workflows Task 6 does not touch — `security.yaml` (`govulncheck` + CodeQL) and `release.yaml` (Go for goreleaser). Operator decision 2026-12-13 ("Go completo + govulncheck").

**Files:**
- Modify: `.github/workflows/security.yaml` (`govulncheck`, `codeql` jobs).
- Modify: `.github/workflows/release.yaml` (`release` job — Go only).

**Interfaces:**
- Consumes: `mise.toml` (pins `go = 1.27.5` and `"go:golang.org/x/vuln/cmd/govulncheck" = "1.11.0"`); Task 5's `.github/actions/setup` composite; Task 4 Makefile targets (`vulncheck`, `release`).
- Produces: every Go-consuming job in these workflows sources Go from mise; govulncheck runs at the mise-pinned version; the `run:` commands invoke Makefile targets.

**Scope notes:**
- `govulncheck`: drop `golang/govulncheck-action`; the composite setup (Task 5) installs the full toolset including govulncheck (pinned 1.11.0 in `mise.toml`), so `make vulncheck` runs the pinned binary via the mise shim. (Historical note: if a per-job allowlist is ever reintroduced, the FULL tool name `go:golang.org/x/vuln/cmd/govulncheck` is required — the short name `govulncheck` is not a valid allowlist entry; verified on mise 2026.11.15.)
- `codeql`: replace `actions/setup-go` with the composite setup (full toolset; CodeQL gets the mise Go). CodeQL's `init`/`analyze` steps run unchanged (they are `uses:` actions, not shell).
- `release`: replace `actions/setup-go` with the composite setup so goreleaser builds with the mise Go, AND replace the `npx … semantic-release` `run:` with `make release` (Task 4 target). **Keep `actions/setup-node`** — Node is not a `mise.toml` tool and semantic-release needs it. Do NOT add Node to `mise.toml` (out of scope). Verify goreleaser still resolves the mise Go on PATH.

- [ ] **Step 1: govulncheck job → composite setup + `make vulncheck`**

Remove the `govulncheck-action` step; replace the checkout + setup steps with the composite setup + a `run: make vulncheck` step. The full toolset includes govulncheck at the pinned 1.11.0.

- [ ] **Step 2: codeql job → composite setup**

Replace `actions/setup-go` with the composite setup. Leave `init`/`analyze` untouched.

- [ ] **Step 3: release job Go → composite setup + `make release` (keep setup-node)**

Replace `actions/setup-go` with the composite setup, keeping it before `goreleaser-action`. Replace the `npx … semantic-release` `run:` with `make release` (the step still supplies `GITHUB_TOKEN` / `GPG_FINGERPRINT` env). Leave `setup-node` and the GPG import untouched.

- [ ] **Step 4: Validate + commit**

```bash
make lint-actions
git add .github/workflows/security.yaml .github/workflows/release.yaml
git commit -m "ci(repo): consolidate tool sourcing in security and release workflows"
```

---

## Task 8: Final verification — local gate (incl. Linux) + dispatch

**Goal:** prove the whole revision locally before merge, then verify on the dispatch run.

- [ ] **Step 1: Local gate on macOS**

```bash
make lint && make lint-actions && make test_unit && make test_acc && make docs-check
make coverage_merge && go tool cover -func=.coverage.out | tail -1   # merged single profile
```

- [ ] **Step 2: Local gate on Linux (the new requirement)**

```bash
make test_unit_linux   # PASS — the regression is fixed and the path works
```

- [ ] **Step 3: Validate the redesigned workflow locally with act**

Using Task 1 Part A's harness, run the redesigned `ci.yaml` through act inside the Lima VM. Confirm the job graph (`needs` gating), the sequential acc-chain wiring, the composite setup action, and the cheap jobs (lint/unit/docs-check/compat) all pass locally. The acc job will still fail to boot Lima VMs (nested virt) — expected; that is the environmental limit, not a workflow defect. This is the last local check before the dispatch spends cloud time.

- [ ] **Step 4: Merge → dev → push → dispatch**

Worktree → `dev` merge (`--no-ff`, multi-commit) → push `dev` → `workflow_dispatch`.

- [ ] **Step 5: Verify the dispatch run**

Confirm: lint + unit green; the sequential acc chain behaves per Task 1's decision (green, or the agreed pivot); SonarQube scans the single merged coverage file. Iterate on any failure (Step 4 of the original Task 17 pattern).

- [ ] **Step 6: Clean up the worktree**

`orca worktree rm --worktree <id> --force --json` after the merge is pushed.

---

## Out of scope (deferred, unchanged)

- Windows unit-test suite (fake-command infra is Unix-only) — separate sub-project.
- SonarQube quality-gate enforcement (report-only).
- Self-hosted/larger runners (unless Task 1's pivot forces the conversation).
