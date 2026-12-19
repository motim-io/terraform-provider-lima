# Design: CI overhaul revision — sequential OS gating, coverage merge, unit fix, acc root-cause

Date: 2026-12-13
Status: proposed (awaiting operator review)
Roadmap: CI and platform
Supersedes (in part): `2026-12-12-ci-overhaul-design.md` — the parallel acc
matrix (Q9/Q16), the SonarQube multi-`reportPaths` coverage source (Q10/Q11),
and the "Windows cells are non-blocking" stance are replaced by the decisions
below. The already-merged work (Tasks 1–16 of `2026-12-12-ci-overhaul.md`:
Linux/Windows acceptance readiness, the shim dispatch fix, the Windows compile
fix + release targets, the registry-ready release config) is **not** reopened —
this revision only changes what the dispatch run proved wrong plus the new
operator mandates.

## Context — what the dispatch run falsified

The first post-merge `workflow_dispatch` run (`49113779390`, on `dev`) failed in
two independent ways that the original design did not anticipate:

1. **The acc matrix never produced a green cell.** All six cells (macOS/ubuntu ×
   Lima 2.3.0/2.3.1 + 2 Windows) failed at `StartInstance`:
   `limactl start … exit status 1: exiting, status={Running:false Exiting:true}`.
   The failure reproduces on **both** macOS and ubuntu hosted runners, while the
   same suite passes on a real local macOS host. Tests that do not boot a VM
   (e.g. `TestAccNetworkIsolation`) pass; every test that calls `StartInstance`
   fails. The root cause lives in the per-instance `ha.stderr.log`, which is
   ephemeral on the runner — it was not captured, so the cause is **unknown**.
   The original design *assumed* Lima VMs boot on GitHub-hosted runners; that
   assumption is unproven and currently false.
2. **A Linux-only unit regression from Task 1b.** `resolveBinaryTarget`
   (added by the shim-dispatch fix) validates the resolved symlink target's
   basename against the expected binary name. On Ubuntu, `/usr/bin/echo` and
   `/usr/bin/cat` are symlinks into `/usr/lib/cargo/bin/coreutils/`, so the
   resolved basename is `echo`/`cat` ≠ `limactl` → the three `TestRunWithStdin*`
   tests (which use `echo`/`cat` as the fake binary `Path`) fail on Linux. On
   macOS those are regular files, so the early-return path skips the name check
   and they pass. The local gate only ran on macOS, so this was never caught.

Both failures share a root process gap: **the design was validated only on a
macOS host and never exercised on the target OSes before merge.** The operator
mandated (2026-12-13): always test locally on the target platforms before
merge.

## Intent

Close the CI overhaul definitively in one implementation loop by:

1. **Fixing the Linux unit regression** without weakening the shim-dispatch
   security validation.
2. **Restructuring the acc/compat jobs** around explicit gating and a strict
   sequential OS order, so a failure early in the chain stops the chain instead
   of fanning out six parallel cells.
3. **Making coverage correct and single-sourced**: merge the unit + acceptance
   coverage into one profile with Go's native `covdata`, and feed SonarQube one
   report path.
4. **Establishing a local multi-OS test path** so the next merge is not
   macOS-only.
5. **Diagnosing the acc VM-boot failure** (the open empirical question) with a
   dedicated logging run, before committing to a final acc-matrix shape.

## Goals

- **Gating — cheap invariants block expensive jobs:** `compat` requires
  `lint` + `unit` (`needs: [lint, unit]`); `acc` additionally requires
  `docs-check` (`needs: [lint, unit, docs-check]`), so a stale-docs failure
  never spends VM time. The asymmetry is deliberate: `compat` also runs on
  `dev` pushes, where `docs-check` is skipped (PR/dispatch-only), so `compat`
  cannot depend on `docs-check` without losing its dev-push signal. `acc` runs
  only on PR/dispatch, exactly where `docs-check` runs, so the extra gate is
  safe there.
- **docs-check as a cheap gate:** `docs-check` moves onto `mise` (like `lint`,
  honoring `mise.toml` as the single toolchain source — it currently uses
  `actions/setup-go`), and joins the `acc` gate. Its trigger widens from
  PR-only to PR + `workflow_dispatch` so a dispatch run keeps a complete gate
  (otherwise a skipped `docs-check` need would skip `acc` by default). Operator
  decision 2026-12-13.
- **Mise as the single toolchain source, repo-wide:** every job gets its
  toolchain from the FULL `mise.toml` toolset via a shared
  `.github/actions/setup` composite action (checkout + `jdx/mise-action`,
  SHA-pinned, one shared cache scope per OS) — no per-job `MISE_ENABLE_TOOLS`
  allowlists, no `actions/setup-go`. `govulncheck` runs via mise at the
  `mise.toml`-pinned version instead of the `govulncheck-action`. The `release`
  job keeps `setup-node` for semantic-release (Node is not a `mise.toml` tool).
  The Brewfile is reconciled against this: `lima` and `jq` leave it (mise.toml
  is the single source; jq 1.8.2 and actionlint 1.7.12 join mise.toml); the
  Brewfile keeps bootstrap (mise), system-level tools mise cannot manage (qemu),
  and local conveniences (opentofu, cloc). This removes the two-source drift
  between `go.mod` and `mise.toml` at the CI boundary and the lima/jq overlap
  between `mise.toml` and the Brewfile (operator decisions 2026-12-13).
- **Compat consolidation:** the compatibility-matrix `validate` job moves from
  `compat.yaml` into `ci.yaml` so it can be gated behind `lint` + `unit`
  (operator decision 2026-12-13).
- **Strict sequential OS order for acc:** `ubuntu-latest` → `windows-latest` →
  `macos-latest`, strict fail-fast — the next OS runs only if the previous one
  passed. Any failure (including a Windows environmental failure) blocks the
  subsequent OSes; macOS runs only if both ubuntu and windows pass. This
  replaces the parallel `[macos, ubuntu] × [2.3.0, 2.3.1]` matrix (Q9) and the
  "Windows cells are non-blocking" stance (Q16).
- **Coverage merge (single source):** switch test targets from `-coverprofile`
  (one text file) to Go binary coverage (`-test.gocoverdir`), merge every
  collected directory into one `.coverage.out` with `go tool covdata textfmt`,
  and point SonarQube at that single file. No reliance on the scanner merging
  multiple `reportPaths`.
- **Makefile as the single command surface:** the Makefile owns every project
  command — coverage generation and the merge included — and every workflow
  `run:` command invokes a Makefile target instead of raw shell. The multi-line
  shell scripts currently inline in the Makefile move to `scripts/*.sh` (the
  Makefile target calls them); CI environment prep (QEMU/KVM/lima) becomes
  Makefile targets delegating to `scripts/ci/` scripts; `semantic-release`
  becomes a `make release` target. GitHub `uses:` actions stay actions — they
  are not shell commands (operator directive 2026-12-13, "Tudo via Makefile").
- **Linux unit regression fix:** the `TestRunWithStdin*` tests stop depending on
  host binaries whose symlink target name is not `limactl`; the
  `resolveBinaryTarget` name validation stays intact (no exclusions, no
  disabled validation).
- **Local multi-OS testing:** a local path to run the unit suite on Linux (and
  the acceptance suite where feasible) before merge, so OS-specific regressions
  are caught locally.
- **Local workflow validation (act harness):** a local `act` harness (inside a
  Lima VM) to validate the workflow structure and cheap jobs with fast feedback
  before any cloud dispatch; the acc VM-boot root-cause still needs a minimal
  dispatch for its logs (see Decisions).
- **acc root-cause investigation:** a diagnostic run that captures the Lima
  `ha.stderr.log` (and related logs) as an artifact, to determine why VMs fail
  to boot on hosted runners.

## Non-goals

- Re-opening the merged Tasks 1–16 (Linux/Windows acceptance readiness, shim
  dispatch fix, Windows compile fix, registry-ready releases) except where this
  revision directly changes them.
- Reworking the fake-command infrastructure for Windows unit tests (still a
  deferred sub-project; Windows unit tests remain out of scope).
- Changing the *scanning logic* of the lint chain, `govulncheck`, or CodeQL
  jobs — what they check stays the same. Their *toolchain sourcing* does change:
  every Go-consuming job moves onto `mise` (see Decisions).
- SonarQube quality-gate enforcement (stays report-only).
- Self-hosted or larger runners (the acc investigation may *inform* a future
  decision about runner class, but this revision does not adopt one).

## Constraints

- `mise.toml` remains the single source of truth for toolchain versions.
- No validation removed; no `//nolint`; `.golangci.yaml` untouched. The
  `resolveBinaryTarget` name validation is a security control and stays.
- Conventional Commits, English, no AI trailers.
- `ci.yaml` uses tag-pinned actions; the SonarQube job keeps its SHA pins.
- Workflow-level `permissions` with per-job grants.
- Execute in a dedicated Orca worktree per AGENTS.md; worker-driven (SDD)
  implementation; this spec/plan lands via the docs-worktree → `dev` flow.

## Decisions (operator, 2026-12-13)

- **Gating:** `acc` and `compat` require `lint` + `unit` to pass first; `acc`
  additionally requires `docs-check` (`needs: [lint, unit, docs-check]`) so the
  cheap docs gate blocks the expensive VM suite. `compat` stays at
  `needs: [lint, unit]` (it runs on `dev` pushes, where `docs-check` is
  skipped).
- **docs-check on mise + dispatch:** `docs-check` switches from
  `actions/setup-go` to `jdx/mise-action` (single toolchain source of truth)
  and its trigger widens from PR-only to PR + `workflow_dispatch`, so the acc
  gate is complete on dispatch (operator chose "docs-check também em
  dispatch").
- **Mise as the single toolchain source, repo-wide (operator chose "Go completo
  + govulncheck"):** every job moves off `actions/setup-go` onto mise. The
  `govulncheck` job drops `golang/govulncheck-action` in favour of mise +
  `govulncheck ./...` (the `mise.toml` already pins govulncheck 1.11.0, so the
  pinned version is what runs). The `release` job takes Go from mise but keeps
  `actions/setup-node` for semantic-release, since Node is not (yet) a
  `mise.toml` tool.
- **Tool sourcing consolidation (operator approved all three, 2026-12-13):**
  (1) `mise.toml` is the single source for every tool the workflows consume —
  it gains `jq = "1.8.2"` and `actionlint = "1.7.12"`; the Brewfile loses
  `lima` (drift: unpinned brew lima vs pinned mise lima — the PATH order
  decided which `limactl` won) and `jq` (moves to mise), keeping only
  bootstrap (mise), system tools mise cannot manage (qemu — verified not a mise
  tool), and local conveniences (opentofu, cloc). (2) No per-job
  `MISE_ENABLE_TOOLS` allowlists — every job installs the full toolset, giving
  identical cache keys and one shared cache scope per OS (install once, restore
  everywhere — the closest thing to a "snapshot" on ephemeral hosted runners;
  removes the per-job env + `cache_key_prefix` bookkeeping and the known
  footgun where allowlists make `install`/`reshim` delete other tools' shims,
  mise #16069). (3) A `.github/actions/setup` composite action centralizes
  checkout + mise (SHA-pinned; `fetch-depth`/`persist-credentials` inputs for
  the sonarqube consumer) so the repeated setup steps live in one file; gate
  jobs stay separate (parallel signals + granular gating per the operator's
  `needs:` design — no job consolidation).
- **Compat consolidation:** the compat `validate` job moves into `ci.yaml`
  (gated), rather than staying a standalone `compat.yaml` job.
- **Makefile/script refactoring (operator directive 2026-12-13, "Tudo via
  Makefile"):** move every inline multi-line Makefile script to `scripts/` and
  have the Makefile target call it; base every workflow `run:` command on a
  Makefile target. This includes the non-project commands — acc environment
  prep (QEMU/KVM/lima) becomes Makefile targets delegating to `scripts/ci/`
  scripts, and `semantic-release` becomes a `make release` target. The
  extraction criterion is exact: a recipe moves to a script when it contains
  shell logic (conditionals, loops, variables, pipelines); a single command or
  short fixed sequence stays inline. GitHub `uses:` actions stay actions.
- **Strict sequential OS order:** ubuntu → windows → macOS, strict fail-fast.
  Windows failure blocks macOS (operator chose "Regra estrita (Windows
  bloqueia)" over a lenient rule).
- **Coverage merge:** merge coverage files into one profile; SonarQube gets a
  single report path. No multiple `reportPaths`.
- **Makefile revision:** the Makefile controls coverage generation + merge.
- **Local testing:** always test on the target OSes before merge; a local
  Linux unit-test path is in scope.
- **Local act harness (operator directive 2026-12-13, "sub o act via limactl e
  execute tudo localmente"):** validate the workflow locally with `act` inside a
  Lima VM (Docker + act + home mount) before spending cloud dispatch time — fast
  feedback on workflow structure and the cheap jobs (lint/unit/docs-check/compat).
  The `acc` job cannot boot Lima VMs under act (nested virtualization on Apple
  Silicon), so its root-cause still needs a minimal cloud dispatch to capture
  `ha.stderr.log` (operator chose "act local + dispatch mínimo só pros logs do
  acc"). The harness is provisioned by Task 1 and reused by Tasks 6 and 8.
- **Task 1 is a hard checkpoint (operator directive 2026-12-13):** after Task 1
  completes — Part A (act) and Part B (cloud) — pause for operator discussion
  before Tasks 2–8 begin; no further task starts until the operator confirms the
  direction.
- **acc investigation first (A):** diagnose the VM-boot root cause (capture
  `ha.stderr.log`) before finalizing the acc-matrix shape; the investigation is
  the first implementation task.
- **Carried forward from 2026-12-12 (unchanged):** hybrid CI philosophy (cheap
  on `dev` push, expensive at the release gate); acc trigger = PR to
  `master`/`staging` + `workflow_dispatch`; language guard in `compat.sh`;
  docs-check at the release gate; release trigger dispatch-only; dependency-
  review removed; registry-ready releases.

## Reconciliation — superseded design points

| 2026-12-12 design | This revision |
|---|---|
| Parallel acc matrix `[macos, ubuntu] × [2.3.0, 2.3.1]`, `fail-fast: false` (Q9) | Strict sequential OS chain ubuntu → windows → macOS |
| Windows acc cells non-blocking (`continue-on-error`, Q16) | Windows is a blocking step in the chain; its failure stops macOS |
| SonarQube `reportPaths=coverage/.coverage.out,coverage-acc/*/.coverage.out` (Q10/Q11) | One merged `.coverage.out`, one report path |
| Coverage via `-coverprofile` (one text file per job) | Binary coverage (`-test.gocoverdir`) + `covdata textfmt` merge |
| Compat matrix a standalone `compat.yaml` job | Compat `validate` consolidated into `ci.yaml`, gated |
| acc/compat ungated | `acc` + `compat` gated behind `lint` + `unit`; `acc` also behind `docs-check` |
| `docs-check` uses `actions/setup-go`, runs PR-only, gates nothing | `docs-check` uses `mise`, runs PR + dispatch, gates `acc` |
| Go-only jobs (`unit`, `docs-check`, `compat`, `codeql`) use `actions/setup-go`; `govulncheck` uses `govulncheck-action`; `release` Go via `setup-go` | All Go comes from `mise`; `govulncheck` runs via mise at the pinned version; `release` keeps `setup-node` for Node |
| Makefile holds inline multi-line scripts; workflows run raw shell (`golangci-lint config verify`, cross-compile loop, `bash scripts/compat.sh`, QEMU/KVM prep, `npx semantic-release`) | Makefile scripts live in `scripts/`; every workflow `run:` invokes a Makefile target (env prep via `scripts/ci/`, `make release`) |
| Local validation macOS-only | Local multi-OS test path required before merge |

## Approaches considered

### Coverage merge: scanner-side vs. explicit merge

- **A — Scanner merges multiple `reportPaths` (original design):** relies on
  SonarQube aggregating several Go text profiles. Fragile: the profiles come
  from separate jobs/runs, the acc cells currently upload nothing on failure,
  and the operator explicitly rejected multiple report paths.
- **B — Explicit merge with Go `covdata` (chosen):** each test job writes binary
  coverage to its own directory (`-test.gocoverdir`); a single merge step runs
  `go tool covdata textfmt -i=<dirs> -o .coverage.out`; SonarQube reads one
  file. Verified empirically on Go 1.27.5 (with and without `-race`): the merge
  produces a single valid profile (`mode: atomic` under `-race`) that
  `go tool cover -func` reads. Go-native, no extra dependency, deterministic.

### acc matrix shape: parallel vs. sequential vs. investigate-first

- **A — Keep the parallel matrix:** rejected — it fanned out six cells that all
  failed for an unknown reason, burning runner time and producing noise without
  signal.
- **B — Sequential chain, design frozen now:** structure ubuntu → windows →
  macOS now and treat the VM-boot failure as a parallel investigation. Risk:
  the chain's semantics (and whether acc is viable on hosted runners at all)
  depend on the unknown root cause.
- **C — Investigate first, then freeze the matrix (chosen, operator "A"):**
  run a diagnostic that captures `ha.stderr.log`, determine the cause, and only
  then finalize the acc-matrix shape. The gating/sequential structure is
  decided now; the matrix's final form (and whether hosted runners can boot
  Lima VMs) follows the evidence.

### Local multi-OS testing: what is actually feasible

- **Linux unit tests in a Lima VM / container:** high value, feasible — catches
  the class of OS-specific unit bugs (like the coreutils symlink regression).
  In scope.
- **Acceptance tests inside a Lima VM:** the acc suite *creates* Lima VMs;
  running it inside a Lima VM is nested virtualization, which
  Virtualization.framework does not support well. Not a reliable local path.
- **Virtualized macOS to mirror the CI runners:** Lima can run macOS guests on
  Apple Silicon, but the hosted-runner restrictions are environment-specific
  and not faithfully reproducible locally; at best a smoke test. Not adopted as
  a gate; the acc root-cause investigation (CI-side log capture) is the real
  diagnostic for that.

### Local workflow validation: act vs. self-hosted runner

- **Self-hosted runner:** would run acc on real hardware (solving the VM-boot
  issue), but it is GitHub-side infrastructure, not a pre-push local test, and
  it carries fork/security trade-offs. Kept as a pivot option in Task 1's
  decision gate; not adopted by this revision.
- **`act` inside a Lima VM (adopted for fast feedback):** `act` (mise 0.2.99,
  `act_Linux_arm64`) runs the workflow in a Lima VM with Docker. It validates
  workflow structure and the cheap jobs (lint/unit/docs-check/compat) with fast
  local iteration. But the `acc` job cannot boot Lima VMs under act (nested
  virtualization on Apple Silicon), so it cannot reproduce the runner boot
  failure — the root-cause still needs a minimal cloud dispatch. Adopted as a
  local feedback loop (Task 1 Part A), not a replacement for cloud diagnosis.

## Risks

- **acc VM boot may be unfixable on hosted runners.** If the investigation shows
  hosted runners fundamentally cannot boot Lima VMs (e.g. no nested
  virtualization for the macOS VZ path, or a QEMU/TCG constraint on ubuntu),
  the acc matrix cannot be a hosted-runner gate and the design must pivot
  (self-hosted runners, a VM-less acc subset, or dropping acc from the hosted
  gate). This is the largest open risk; the investigation resolves it.
- **Strict sequential order hides downstream signal.** If ubuntu fails for an
  environmental reason, windows and macOS never run, so a macOS-only regression
  could be masked. Mitigation: the chain is a release-gate signal, and the
  investigation + local multi-OS testing reduce reliance on it.
- **Coverage merge changes the Makefile contract.** `make test_unit` /
  `make test_acc` / `make test` change output format; any script or job that
  reads `.coverage.out` directly must still work (the merged file keeps the same
  name and the text format `go tool cover` / SonarQube expect).
- **Local Linux test path adds maintenance.** A Lima-VM or container-based unit
  run is a new local dependency; it must stay cheap and not become a second
  source of truth.

## What's left to the builder

- **Resolved (2026-12-13):** the diagnostic-run mechanics for capturing
  `ha.stderr.log` — the acc tests delete their Lima home twice (per-test
  `t.Cleanup` in `accHome()` + the TestMain sweep), so a plain post-test
  upload finds nothing. The plan adds a `TF_ACC_KEEP_HOME` gate that copies
  instance logs to a staging dir before the per-test cleanup; the upload glob
  is `${{ runner.temp }}/lima-logs-staging/**/*.log` (OS-portable).
- The local Linux unit-test harness (Lima VM vs. container) — pick the cheaper,
  more reproducible one. The image must reproduce the regression class
  (`ubuntu-latest` = 26.04, symlinked cargo-coreutils); the plan's Task 2 Step 2
  makes "FAILS on the three `TestRunWithStdin*` tests" the validity check.
- The precise Makefile target shapes (the spec fixes the format and the merge
  command, not every line).
- How the sequential chain is expressed in GitHub Actions (chained jobs with
  `needs`, vs. a single job with ordered steps) — the builder chooses, keeping
  the strict fail-fast semantics.
- **Resolved (2026-12-13, verified on mise 2026.11.15):** the
  `MISE_ENABLE_TOOLS` value for the go-based govulncheck tool is the FULL name
  — `go,go:golang.org/x/vuln/cmd/govulncheck` (the short name `govulncheck` is
  not a valid allowlist entry and silently enables only `go`). The shim lands
  on PATH at the pinned version.
