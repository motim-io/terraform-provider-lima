# Design: CI overhaul — version matrix, SonarQube consolidation, Windows support

Date: 2026-12-12
Status: proposed (operator design decisions confirmed 2026-12-12, grilling session Q1–Q16)
Roadmap: CI and platform
Supersedes (in part): `2026-12-12-sonar-coverage-design.md` — the SonarQube job
moves from `security.yaml` to `ci.yaml` and consumes coverage artifacts instead
of re-running `make test`; the trigger design is replaced.

## Intent

Three fronts converge into one CI overhaul:

1. **CI gaps.** PR #2 exposed: a dead trigger (the `acc` job gates on a
   `schedule` event that no longer exists), the language guard lost when the
   `examples` job was replaced by the compatibility matrix, `docs-check`
   running nowhere, incomplete paths filters, a release trigger that would cut
   the final release on `master` push, and a `dependency-review` job failing on
   the SonarSource actions' LGPL-3.0 license.
2. **Lima version compatibility matrix.** The provider supports Lima
   `[2.3.0, 2.3.1]` (`domain.MinLimactlVersion` .. `maxTestedLimactlVersion`),
   but CI tests one version on one OS. The matrix must cover the supported
   version range across supported hosts. Linux is a supported target — the
   acceptance tests are not Linux-ready (VZ-specific tests, aarch64-only
   image); that adaptation is the prerequisite.
3. **Windows support.** Lima ships Windows hosts (native QEMU driver, WHPX
   accelerator — no WSL required; verified in the pinned source). The release
   spec (`2026-12-11-release-versioning-design.md`) already planned
   `windows/amd64`, excluded from GoReleaser because the code does not compile
   for Windows (`syscall.SysProcAttr.Setsid`, Unix-only, in `transport.go` +
   `ssh_transport.go`). The operator decided (2026-12-12): restore Windows
   support — compile fix, release artifact, CI verification, optional acc cell.

## Goals

- **CI philosophy (hybrid):** cheap invariants on every `dev` push; expensive
  invariants only at the release gate (PRs to `master`/`staging`). Local
  `make` is for iteration, not the gate.
- **acc trigger:** PRs to `master`/`staging` + `workflow_dispatch`; remove the
  dead `schedule` condition and the stale "run weekly" comment.
- **Version matrix:** the `acc` job runs `[macos-latest, ubuntu-latest] ×
  [Lima 2.3.0, 2.3.1]` — exactly the supported version range — plus optional
  (non-blocking) `windows-latest` cells. Lima versions installed via mise
  (single source of truth).
- **Linux acceptance readiness:** host-arch-aware test image, OS guard for the
  VZ-specific test, host-native edit config — adaptation, not skipping.
- **Multi-call shim fix (added during execution, Task 1b):** a helper
  parameterized by binary name resolves the symlink, validates the resolved
  target by name (the expected binary or the `mise` dispatcher — any other name
  is an error), and execs with `argv[0]` = the invoked name, so mise shims
  dispatch correctly — a clean `make test_acc` on mise-shim hosts (the repo
  pins lima in `mise.toml`, so every dev machine has the shim; the CI matrix
  installs Lima via mise too).
- **Windows support:** platform-specific `SysProcAttr` helper (compile fix),
  GoReleaser `windows/{amd64,arm64}` restored, blocking cross-compile check in
  CI (both arches), optional Windows acc cells (`continue-on-error`), docs note.
- **Registry-ready releases:** GoReleaser emits the Terraform Registry asset
  contract (`..._SHA256SUMS` + `..._manifest.json` + GPG `..._SHA256SUMS.sig`)
  and the release workflow imports the signing key. Registry registration
  (Terraform Publish UI; OpenTofu issue-form submission) is a one-time operator
  act — checklist in the plan.
- **SonarQube consolidation:** the job moves to `ci.yaml` (artifacts do not
  cross workflows), consumes coverage artifacts from the `unit` + `acc` jobs
  (no `make test` re-run), runs on `dev` pushes (unit-only coverage) and
  release PRs (full coverage). Secretless OIDC, SHA-pinned actions, fork
  guard, `fetch-depth: 0`, report-only.
- **Language guard:** restored as a pre-check in `scripts/compat.sh` (fails
  before any CLI download; runs locally and in CI).
- **docs-check:** release gate (PRs to `master`/`staging`).
- **Release trigger:** remove `[master]` from push branches — the final
  release is cut by deliberate `workflow_dispatch` only.
- **Paths filters:** completed across all workflows.
- **dependency-review:** removed — `govulncheck` + CodeQL + Dependabot alerts
  cover the vulnerability axis without useful overlap (analysis below).

## Non-goals

- Running the unit test suite on Windows — the fake-command infrastructure is
  shell-script-based (`#!/bin/sh`, Unix-only); reworking it is a follow-up
  sub-project.
- Windows acceptance tests as a blocking signal — hosted Windows runners lack
  nested virtualization; VM-backed tests fail as an environment constant. The
  Windows cells are best-effort (optional).
- Quality-gate enforcement (wait-for-gate) — SonarQube stays report-only.
- Larger or self-hosted runners.
- Changes to the lint chain or the `govulncheck`/CodeQL jobs (beyond paths
  filters).

## Constraints

- `mise.toml` is the single source of truth for toolchain versions (go,
  golangci-lint, govulncheck, lima); CI installs through mise.
- No validation removed without a coverage analysis; no `//nolint`;
  `.golangci.yaml` untouched.
- Conventional Commits, English, no AI trailers.
- `ci.yaml` uses tag-pinned actions; the SonarQube job keeps the SHA pins it
  carried from `security.yaml`.
- Workflow-level `permissions` with per-job grants.
- The matrix bounds pin exactly the supported range: 2.3.0 =
  `domain.MinLimactlVersion`, 2.3.1 = `maxTestedLimactlVersion`.
- Execute in a dedicated Orca worktree per AGENTS.md; worker-driven (SDD)
  implementation.

## Decisions (grilling session, 2026-12-12)

- **Q1 — Hybrid CI philosophy:** cheap → `dev` push; expensive → release gate.
- **Q2 — acc trigger:** PR `master`/`staging` + dispatch; remove the dead
  `schedule` condition and the stale comment.
- **Q3 — Language guard:** relocate to `compat.sh` as a pre-check.
- **Q4 — docs-check:** release gate (PR `master`/`staging`).
- **Q5 — release.yaml:** remove `[master]` from push branches; the final
  release is dispatch-only.
- **Q6 — Paths filters:** complete them (Makefile, mise.toml, `scripts/**`,
  `templates/**`, `docs/**`, `.releaserc.json`).
- **Q7 — acc tests not Linux-ready (verified):** VZ tests + aarch64-only
  image; adaptation required before the Linux cells.
- **Q9 — Full matrix:** OS × Lima versions; every combination runs.
- **Q10 — SonarQube consumes the matrix coverage**, no `make test` re-run.
- **Q11 — SonarQube moves to `ci.yaml`** (artifacts do not cross workflows).
- **Q12 — SonarQube on `dev` pushes** (unit-only coverage, early quality
  feedback) **and release PRs** (full coverage).
- **Q13 — Single phased plan.**
- **Q14 — Windows host support verified in source** (see investigation below);
  Windows excluded from blocking matrix cells.
- **Q15 — dependency-review removed** (coverage analysis below). Side effect:
  the SonarSource LGPL-3.0 conflict disappears — the SonarQube job keeps the
  official SHA-pinned actions.
- **Q16 — Windows CI shape:** real support (compile fix + release artifact +
  blocking cross-compile check + docs) **plus** optional Windows acc cells
  (`continue-on-error` via the `matrix.experimental` pattern).
- **Windows arches (operator, 2026-12-12):** ship both `windows/amd64` and
  `windows/arm64` — Lima distributes official Windows-ARM64 binaries and the
  provider is arch-agnostic Go. The cross-compile check covers both arches;
  the optional acc cells stay on `windows-latest` (amd64).
- **Registry publishing (operator, 2026-12-12):** in scope for this plan — the
  release spec (2026-12-11) deferred it; the operator chose to make the first rc
  cycle registry-ready. Terraform Registry: signed releases required (GPG,
  RSA/DSA — not ECC), strict asset names; the one-time Publish-UI registration
  creates the release webhook, after which versions ingress automatically.
  OpenTofu Registry: automatic indexing after a one-time issue-form registration
  (UI only — CLI/API submissions are rejected); separate signing-key flow.
  Registry namespace is `motim-io/lima` — the release spec's `motim/lima` is
  stale.
- **Task 1b — multi-call shim fix (operator, 2026-12-12):** in scope, executed
  before Task 2. Discovered during Task 1 verification (pre-existing, proven by
  stash): mise installs `limactl` as a shim (symlink → the multi-call `mise`
  binary); `verifyBinarySafe` resolved the symlink and exec'd the target with
  `argv[0]` = the target path, so mise ran as mise instead of limactl (48 acc
  test failures on hosts where the shim precedes the real binary in PATH). The
  repo pins lima in `mise.toml`, so every dev machine has the shim; the CI
  matrix installs Lima via mise too. Fix: a helper parameterized by binary name
  resolves the symlink, validates the resolved target's basename (the expected
  binary — `limactl`/`ssh` — or the `mise` dispatcher; any other name is an
  error), and execs with `argv[0]` = the invoked name (feasibility verified:
  `exec -a limactl mise list` → the correct instance list; `--version` masks
  the wrapper/CLI difference — `exec -a lima mise list` dispatches to the 1.6KB
  `lima` wrapper and breaks). The symlink itself is valid — mise's intended
  multi-call mechanism; the bug was the exec discarding the invocation name.

## Windows support investigation (Q14/Q16 evidence)

From the pinned Lima source (`external/lima-source`, v2.3.x):

- `DefaultDriver()` (`pkg/limatype/lima_yaml.go:439`): `darwin → VZ`,
  **everything else → QEMU** — Windows hosts default to native QEMU.
- The QEMU driver has explicit Windows support (`pkg/driver/qemu/qemu.go`):
  QEMU ≥ 11.0.0 minimum, `dsound` audio, `qemu64` CPU on Windows amd64, and
  the `whpx` accelerator (Windows Hypervisor Platform — a Hyper-V feature,
  **not** WSL). `Accel()` returns `whpx` unconditionally on Windows (no TCG
  fallback, unlike darwin/linux).
- WSL2 is opt-in (`vmType: wsl2`, Windows-only driver) and requires WSL
  installed (`IsWSLInstalled()` check, `pkg/driver/wsl2/vm_windows.go:223`).
- HCS: declared in `VMTypes` and the driver package exists, but no
  `lima-driver-hcs` binary ships — unreachable in released Lima.
- Lima ships Windows binaries: `lima-2.3.1-Windows-AMD64.zip` and
  `lima-2.3.1-Windows-ARM64.zip` verified in the v2.3.1 release assets —
  Windows ARM64 is a Lima-distributed host; the provider ships
  `windows/arm64` artifacts too (Go 1.27.5 supports the platform; the
  codebase has no arch-specific production code; the `//go:build windows`
  split covers both arches).
- Windows ARM64 runtime caveat: the QEMU driver's `Accel()` returns `whpx`
  for the native arch on Windows (`pkg/driver/qemu/qemu.go:1294`) — WHPX is
  x86 virtualization technology and that branch has no TCG fallback — so VM
  execution on Windows ARM64 hosts via QEMU is unverified on the Lima side
  (WSL2 `vmType` remains the viable path there). The provider's deliverable
  is arch-agnostic (compile + artifact); the docs note makes no runtime
  claim beyond what Lima verifies.

Provider blocker: `syscall.SysProcAttr.Setsid` (Unix-only field) in
`internal/lima/transport.go:98` and `internal/lima/ssh_transport.go:285` —
the **only** `syscall` usage in production code (verified by grep). Fix:
platform-specific helper files (`//go:build` split). GoReleaser already
planned `windows/amd64` (`2026-12-11-release-versioning-design.md:98`); the
exclusion comment in `.goreleaser.yaml` names this exact follow-up.

CI constraint: GitHub-hosted Windows runners lack nested virtualization (no
WHPX/Hyper-V) — VM-backed acc tests fail as an environment constant, not a
regression signal. Hence the Windows cells are optional, and the blocking
Windows signal is the cross-compile check + the release artifact.

## Approaches considered

### dependency-review: remove vs keep (Q15)

The job failed on PR #2: the SonarSource actions are LGPL-3.0 (verified via
the GitHub API), denied by the repo's `deny-licenses`. Options:

- **A — Replace the actions with `run` steps** (curl OIDC exchange + direct
  scanner): keeps the actions' functionality out of the workflow dependency
  graph, but hand-rolls the OIDC exchange (fragile, undocumented API surface).
- **B — Allow-list LGPL-3.0:** an exclusion — forbidden by the operator's
  "no disabling validations, no exclusions" constraint.
- **C — Remove the job (chosen).** Coverage analysis: `govulncheck` gates
  reachable Go vulnerabilities on every trigger; CodeQL covers SAST;
  Dependabot alerts (verified active, 0 open) monitor the **full** go.mod
  graph continuously. The dependency-review's unique delta (unreachable
  vulnerable dependencies at PR time) is narrow for a Go-only repo and is
  already covered by Dependabot alerts (notify-only). The license check is
  deprecated upstream (`deny-licenses` #938/#958) and the operator liberalized
  the GPL family. The action itself is **not** deprecated (v5.0.1, node24) —
  the warning was about the option.

Side effect: with the job gone, nothing flags the SonarSource actions'
license — the SonarQube job keeps the official SHA-pinned actions.

### SonarQube coverage source (Q10/Q11)

Artifacts do not cross workflows → the job must live where the coverage is
produced (`ci.yaml`). It consumes the `unit` + `acc` matrix artifacts instead
of re-running `make test` (expensive — and `make test` on Linux was the old
failure mode: `brew` does not exist on Linux runners, and the VZ tests were
not Linux-ready). On `dev` pushes only `unit` runs (acc is release-gated), so
the scan carries unit-only coverage; coverage completes at the release gate.
Accepted trade-off (Q12): early quality feedback, coverage maturing per gate.

### Windows CI shape (Q16)

- **A — Support without an acc cell (recommended by the analysis):** avoids
  permanent noise; the blocking signal is the cross-compile check + release
  artifact.
- **B — Support + optional acc cells (chosen by the operator):** best-effort
  signal — version/disk/network tests may pass on Windows; VM tests fail as an
  environment constant; non-blocking via `continue-on-error: ${{
  matrix.experimental }}`.
- **C — Support + dedicated VM-less Windows job:** more work (accHome
  adaptation + empirical verification of which tests pass); deferred.

## Risks

- **Linux KVM availability:** standard `ubuntu-latest` runners may lack
  `/dev/kvm` → Lima falls back to TCG (software emulation, slow) → the acc
  suite may exceed its timeout. GitHub's docs are ambiguous (Android
  hardware acceleration is advertised for Linux runners; nested-virt is
  documented for larger runners). Mitigation: a KVM probe step in the Linux
  cells; raise `-timeout` or reconsider the runner class if the probe shows
  TCG. The probe settles it empirically.
- **mise Lima version pinning:** `mise x lima@<ver>` override semantics must
  be verified locally before relying on them; fallback: a CI-local `mise.toml`
  edit per cell (the workspace is throwaway).
- **Windows cell noise:** the optional cells fail on VM tests every run; the
  team must read them as best-effort. `accHome()` (`/tmp`) needs Windows
  adaptation before the cells produce any signal.
- **Windows ARM64 runtime:** the provider ships `windows/arm64` artifacts,
  but Lima's QEMU path on Windows ARM64 hosts is unverified (`whpx` for the
  native arch, no TCG fallback — see investigation). Windows ARM64 VM
  failures reported by users would be a Lima-side gap, not a provider
  regression; the docs note stays artifact-level.
- **SonarQube coverage merge:** multiple coverage files (unit + up to 4 acc
  cells) must merge correctly in the scanner; `reportPaths` glob support is
  verified during implementation (fallback: flatten the files first).
- **Edit semantics on Linux:** an edit config with empty `VMType`/`MountType`
  must leave the instance's host-native values unchanged (`omitempty` →
  `limactl edit` preserves); verified empirically in the Linux cells.
