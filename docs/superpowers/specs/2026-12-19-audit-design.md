# Audit Design — 2026-12-19

Daily read-only audit of the terraform-provider-lima repository. Audits the
committed state of `dev` at `fad5d33`. Uncommitted working-tree changes are
treated as developer WIP and are not reported as findings.

**Audit timeline note**: this audit was initiated 2026-12-12 against HEAD
`27fb995`, interrupted by a server restart, and completed 2026-12-19. In the
interval a large CI-overhaul merge (~50 commits, including Windows host support)
landed on `dev`, moving HEAD to `fad5d33`. Every finding below was re-validated
against `fad5d33`; files changed by the overhaul (README.md, limactl.go) were
re-checked and findings confirmed intact or strengthened.

## Methodology

Six audit areas were dispatched as OpenCode subagents in two batches of three
(to respect the oMLX memory guard, which kills >3 concurrent dispatches). Each
subagent received the current file listing and key facts to prevent the
stale-training-context false positives that plagued the 2026-12-11 audit. Areas
4 and 5 were each dispatched twice (original against `27fb995`, re-dispatch
against `fad5d33` after the server restart and CI overhaul); both dispatches of
each area survived and returned complementary findings, which were merged. After
dispatch, every raw finding was validated by the orchestrator against the
committed state of `fad5d33` using targeted `grep`, `sed`, `git show`, Go
toolchain source, the Lima v2.3.1 source submodule, and live GitHub/web fetches.
Findings were discarded when they referenced non-existent files, described
patterns not present in the codebase, or claimed inaccuracies that turned out to
be correct.

1. **Markdown quality** — accuracy and consistency of `AGENTS.md`,
   `ROADMAP.md`, `CONTRIBUTING.md`, `README.md`, `docs/index.md`.
2. **SOLID / KISS / DRY** — code quality in `internal/provider/` and
   `internal/lima/`.
3. **Guardrails** — lint, test, CI, and Makefile guardrail integrity.
4. **limactl gap** — coverage of `limactl` subcommands vs. provider needs,
   including the new Windows transport path.
5. **Reference gap** — feature parity with `external/reference-provider/`.
6. **Best practices** — Terraform/OpenTofu provider conventions and publication
   readiness.

## Validation context

The 2026-12-11 audit suffered a ~1.7% validation rate because subagents operated
on stale training context and cited non-existent files. This audit mitigated that
by giving each subagent the current file listing, instructing them to verify every
line number before reporting, and re-validating every finding against committed
state. The validation rate improved dramatically (~29/31 unique findings). Area 4
additionally verified flags against the Lima v2.3.1 source submodule, and the
CRITICAL Windows finding was confirmed directly against the Go toolchain source.

The CI overhaul between `27fb995` and `fad5d33` changed README.md (108 lines) and
internal/lima/limactl.go (610→712 lines). Findings citing unchanged files
(AGENTS.md, ROADMAP.md, setexpr.go, domain/types.go, plan_modifiers.go, model.go,
data_source_*.go, service.go, limactl_instance.go, resource_instance_edit.go,
config-router.go, units.go, socketpath.go) were confirmed via `git diff --name-only`
to be untouched. README.md and limactl.go findings were re-verified directly; one
Area-5-original finding (the "already exists" matcher) had stale citations because
limactl.go changed — the substance was re-located to limactl_instance.go/disk/network.go
and corrected before inclusion.

## CRITICAL finding

### A4-C1 — Binary-safety check rejects every binary on Windows hosts

**Severity: CRITICAL. Effort: low. Value: high. Area: limactl gap (re-dispatch).**

`resolveBinaryTarget` (internal/lima/limactl.go:296-320) checks
`info.Mode().Perm()&0o002 != 0` for regular files (line 303) with **no
`runtime.GOOS` gating** — only the symlink branch (line 315) is Linux-gated. On
Windows, Go's `os.Lstat` synthesizes mode **0666** for every non-read-only
regular file (verified directly in the toolchain source: `$(go env GOROOT)/src/os/types_windows.go`,
`fileStat.mode()`: `if FileAttributes&FILE_ATTRIBUTE_READONLY != 0 { m |= 0444 }
else { m |= 0666 }`). So `0666 & 0o002 = 2 ≠ 0` is **always true** for
`limactl.exe`. Every `LocalTransport.Run` (transport.go:78) and every
`SSHTransport.runRemote` for `ssh.exe` (ssh_transport.go:267) fails with
"limactl binary is world-writable, refusing to execute" before limactl ever runs.

**Impact**: the advertised Windows host support (templates/index.md.tmpl — "The
provider manages Lima on macOS, Linux, and Windows hosts… ships windows/amd64 and
windows/arm64 artifacts") is **100% non-functional**: every resource and data
source fails on a Windows control machine. Not caught by CI — the lint job only
cross-compiles (`GOOS=windows go build/vet`); the experimental `windows-latest`
acceptance cell runs unit tests skipped and fails before VM logic. The Windows
commit (ecdb8e1) added the `SysProcAttr` branch but did not touch binary
resolution, and no test or comment acknowledges Windows mode bits (the Linux
symlink special-case at limactl.go:310-314 shows the author considered per-OS
Lstat behavior but missed Windows).

**Fix**: gate the world-writable perm check on `runtime.GOOS` (mirroring the
existing Linux symlink handling), or skip it entirely on Windows where mode bits
are synthesized and carry no security signal.

## Validated findings (by area, ROI-ordered)

Severity reflects user/production impact; value reflects benefit of fixing.
IDs are stable references used in the remediation plan and ROADMAP entry.

### Area 6 — Best practices (publication correctness)

**A6-M1 — Declared registry address points to an unclaimable namespace.**
MEDIUM / low effort / high value.

`main.go:36` declares `registryAddress = "registry.opentofu.org/motim/lima"`, and
every user-facing reference uses the same address: README Quick Start,
`docs/index.md`, and all 8 `examples/*/main.tf` say `source = "motim/lima"`. But
the git remote org is `motim-io`, and live GitHub verification confirms: (a) the
repository was **renamed** to `github.com/motim-io/terraform-provider-lima`
(fetching the old `opentofu-provider-lima` URL redirects to it); (b)
`github.com/motim` is an **unrelated user** (Moti Meir, 0 public repos) — the
`motim` namespace is unclaimable. The registry derives the provider namespace from
the GitHub org owning the `terraform-provider-NAME` repo, so publication yields
`motim-io/lima`, not `motim/lima`. Every documented example fails `tofu init`
after publication. Related: `go.mod:1` and the ROADMAP Blocked entry (reserving
`github.com/motim/terraform-provider-lima`) are stale for the same reason. **Fix**:
decide the canonical identity (evidence points to `motim-io`), then update main.go,
go.mod, README, templates/index.md.tmpl (+ `make docs`), examples, and ROADMAP.

### Area 4 — limactl gap (behavioral bugs + Windows)

**A4-M1 — Clone path silently drops `protected` and `autostart`.**
MEDIUM / low effort / high value.

`Service.CreateInstance` applies protection/autostart as post-create side effects
via `applyCreateControls` (service.go:336), but `Service.CloneInstance`
(service.go:347) never calls it. The `applyCreateControls` doc comment
(service.go:827-831) explicitly says "limactl create/edit/**clone** reject
--protected and --autostart as unknown flags" — proving the author knew clone
needed side effects but did not wire them. With `clone_from` + `protected=true`:
refresh overwrites state with the live value, so declared protection is not in
effect after first apply. With `clone_from` + `autostart=true`: **permanent** —
there is no autostart read-back, state records the plan's `true`, and
`applyAutostart` (plan==state) never re-enables; the instance never autostarts
while state claims it does. **Fix**: call `applyCreateControls` in CloneInstance,
mirroring CreateInstance.

**A4-M2 — Clone path drops declared list/object/map attributes.**
MEDIUM / low effort / high value.

`Controller.CloneInstance` (limactl_instance.go:233-247) passes only
`resolved.OverrideFlags` to `limactl clone`; the `SetExpressions` computed by
ConfigRouter for the same config are never passed (they ride only on EditInstance).
But `limactl clone` registers the full edit flag set including `--set` (verified
against Lima v2.3.1 source `cmd/limactl/clone.go`). Result: with `clone_from`,
declared list/object/map attributes (`mounts`, `port_forwards`, `additional_disks`,
`networks`, `dns`, `block_devices`, `param`, `video`, `vm_opts`, `ssh`) are
silently dropped at create — only the five scalar override flags apply. State keeps
plan values; divergence persists until an explicit refresh. **Fix**: append `--set`
expressions in CloneInstance (identical YQExpressions path as edit).

**A4-M3 — Renaming an autostart-enabled instance silently breaks autostart.**
MEDIUM / medium effort / medium-low value (partly upstream).

`limactl rename` has zero autostart handling (verified against Lima v2.3.1 source),
and autostart entries are keyed by instance name. After `applyRename`, the old
launchd/systemd entry points at the vanished name and the new name has no
registration. The provider never re-registers (no autostart read-back exists in
production code — verified), so state.Autostart stays `true` and `applyAutostart`
no-ops forever. The instance never autostarts; state lies permanently. Root cause
is partly upstream (Lima's rename should migrate the entry). **Fix**: provider
mitigation — re-run `EnableAutostart(newName)` after a successful rename when
autostart is declared; full fix requires upstream.

**A4-M4 — Mutability classifier mislabels `protected`/`running` as "Requires
replacement".** MEDIUM / low effort / medium value.

`protected` and `running` are `Optional+Computed` with
`PlanModifiers: [UseStateForUnknown()]` (resource_instance_schema.go:204-216) and
are handled **in-place** by `applyUpdateChanges` → `applyProtected`/`applyRunning`
(resource_instance_edit.go:33,55). But the doc classifier (`classifyPlanModifiers`,
mutability.go:73-75) rule 3 — `if len(modifiers) > 0 { return MutabilityReplace }`
— catches `UseStateForUnknown` (a non-replacement modifier) and labels them "Requires
replacement" in the generated `docs/resources/instance.md:566,569`. Users would fear
that toggling `running=false` (stop VM) destroys/recreates the instance. **Fix**:
exclude known non-replacement modifiers from rule 3, or classify Optional+Computed-
with-only-UseStateForUnknown as InPlace.

**A4-L1 — Max-version compatibility warning is computed and discarded.**
LOW / low effort / low value.

`limactl.go` discards the first return value of `validateLimactlVersion`
(`_, err = validateLimactlVersion(...)`), and the only method that surfaces it
(`CheckVersion`) has no production caller. With a limactl newer than
`maxTestedLimactlVersion` (2.3.1), the provider runs silently with no
"compatibility unverified" advisory. The min-version gate works correctly. **Fix**:
log or surface the warning in the user-facing flow.

**A4-L2 — Socket-path budget hardcodes the macOS limit on all platforms.**
LOW / low effort / low-medium value.

`helpers/socketpath.go:25` sets `UnixPathMax = 104` ("the macOS limit") and applies
it unconditionally, feeding both the apply-time guard `validateSocketPath`
(limactl.go) and the plan-time check (resource_instance_template.go). Lima's own
create-time guard uses `osutil.UnixPathMax`, which is **108 on Linux and Windows**
(104 only on macOS/BSD). On Linux/Windows hosts, instance names whose socket path is
104-107 chars are rejected with `ErrSocketPathTooLong` even though `limactl create`
would accept them. Narrow band, real divergence. **Fix**: platform-aware constant.

### Area 5 — Reference gap (correctness bugs + adoption candidates)

**A5-M1 — Size handling: dual-unit semantics split across create/edit paths.**
MEDIUM / medium effort / **high value** (top Area-5 finding).

`parseSizeToGiB` (config-router.go:159-183) uses the decimal-aware
`helpers.ParseSize` ("4GB" → 4×10⁹ bytes) then `GiBFlagValue` → `--memory=3.7252903`,
while Lima parses the create-time YAML `memory = "4GB"` with binary `RAMInBytes`
(→ 4 GiB) and the schema docs teach "`4GB` equals `4GiB`"
(resource_instance_schema.go:109-112). Result: **every unrelated edit silently
shrinks VM memory ~7%** (4 GiB → 3.725 GiB). `ApplyInstance` never refreshes
Memory/Disk (model.go:126-157), so Terraform never shows the divergence. Worse,
when `GiBFlagValue` rejects (float32 precision), `parseSizeToGiB` **falls through**
to `Sscanf("%f")`, which drops the unit — `"16777217KiB"` → `--memory=16777216`
(≈16 PiB instead of 16 GiB, ×2²⁴). The reference eliminates the class with IEC-only
`ParseSize` + hard rejection (no fall-through). **Fix**: propagate the error through
`parseSizeToGiB`/`buildOverrideFlags` (no fall-through) and adopt IEC-only semantics
matching Lima's binary `RAMInBytes`.

**A5-M2 — Disk delete always passes `--force` with no in-use guard (data loss).**
MEDIUM / low effort / medium value.

`Controller.DeleteDisk` (limactl_disk.go:46-50) always runs `disk delete --force`.
Lima's `--force` bypasses both the running-instance refusal and the referenced-by-
stopped skip (verified against Lima source `cmd/limactl/disk.go`), so destroying a
disk held by a **running** instance deletes its backing store underneath the live VM.
The provider already owns the exact capability — `domain.Disk.InUse()` (types.go) —
but it has **zero production callers** (verified). Reachable via `destroy -target`,
cross-state references, or instances created outside Terraform. **Fix**: check
`InUse()` before delete/resize and refuse with a diagnostic naming the holding
instance (~10 lines in `Service.DeleteDisk`/`ResizeDisk`).

**A5-M3 — `ApplyDisk` canonicalizes `size` into state, producing perpetual no-op plans.**
MEDIUM / low effort / medium value.

`ApplyDisk` (model.go:167-180) overwrites the user's spelling with
`helpers.FormatSize(live bytes)` in Create, Read, and Update refresh. A user writing
`size = "20480MiB"` gets state `"20GiB"`; config ≠ state forever → permanent "1 to
change" whose apply does nothing (Update resizes to the same byte count; Lima accepts
same-size resize as a no-op). Worse edge: if the disk is attached to a running
instance, that same no-op apply **fails** with "Disk In Use" — a permanently
un-appliable configuration. The reference fixes this with an `observedSize` pattern
(keep the configured spelling whenever `ParseSize(configured) == observedBytes`).
**Fix**: apply the `observedSize` pattern in `ApplyDisk`.

**A5-M4 — Context-aware lock acquisition.** MEDIUM / medium effort / medium value.

Our `KeyedLock.Lock(key string)` (keyed-lock.go:40-53) blocks on a bare `sync.Mutex`
with no cancellation path, and the `SharedSetupLock` interface (service.go:105-108)
hardcodes that signature. The reference's `KeyedMutex.Lock(ctx, key) (func(), error)`
(locks.go:53-96) checks `ctx.Err()` and is cancellable. This matters because
`AwaitSharedSetup` holds the home-wide lock for the *entire* duration of every
mutation (deliberate per AGENTS.md), so under Terraform parallelism every concurrent
create/delete serializes behind it. If operation B's timeout ctx expires or the user
Ctrl-C's while B waits on A's home lock, B cannot abort — it blocks past its own
deadline. **Fix**: make `KeyedLock.Lock` ctx-aware (the 12 `withLock` call sites
already have ctx in scope).

**A5-M5 — No release-invariant guard tests.** MEDIUM / low effort / medium value.

The reference's `release_test.go` pins three invariants that no build/provider test
catches but that break every `tofu init` against the published provider: (a) manifest
declares version 1 + protocol `["6.0"]`; (b) `.goreleaser` publishes the manifest
under both `checksum.extra_files` and `release.extra_files` with the same registry
filename; (c) the provider address in main.go agrees with the Makefile install path.
All three of our equivalents are currently *correct* (verified), but grep confirms
**zero Go tests reference either file**. These are cheap file-reading unit tests (we
already have meta-tests like docs_accuracy_test.go). **Fix**: add guard tests mirroring
release_test.go (adapted to our file spellings/namespace — note A6-M1 changes the
address).

**A5-L1 — `clean_lima` not robust against protected leftovers.**
LOW / low effort / medium value.

Lima's `instance.Delete` refuses protected instances *even with `-f`* (verified
against Lima source). Our acceptance suite creates protected `tf-lima-*` instances
(`TestAccInstanceProtectUnprotect`, limactl_instance_acc_test.go:249), and a Ctrl-C
skips `t.Cleanup`. Makefile `clean_lima` (Makefile:186-188) does bare
`limactl delete -f` with no unprotect step and no `|| true`, so a leftover protected
instance makes xargs exit non-zero, aborting the line — and since `test_acc`/`test`
depend on `clean_lima`, every subsequent test run is blocked until manual
`limactl unprotect`. **Fix**: unprotect before delete and collect failures instead of
stopping (keep our `tf-lima-*` prefix scoping — a stronger safety property than the
reference's).

**A5-L2 — Interrupted acceptance runs leave orphaned VMs; sweep can worsen them.**
LOW / medium effort / medium value (developer-facing).

Our TestMain sweep only runs on normal exit; Ctrl-C during `make test_acc` skips
every `t.Cleanup`, leaving running VMs in isolated `/tmp/lima-test-*` homes.
`make clean_lima` only touches the **default** home (bare `limactl list --json`,
Makefile:186-189), so it never reclaims those. A later clean-exit run's
`sweepOrphanTempDirs` `RemoveAll`s all `/tmp/lima-test-*` dirs with no running-VM
check, deleting the bookkeeping of a killed run's still-running VMs. The reference
provides an explicit `-sweep` test-binary entry point with instance-before-disk
deletion order. **Fix**: on-demand sweep entry reusing existing sweep funcs +
running-VM-aware home cleanup. (Related to A5-L1; distinct mechanism.)

**A5-L3 — `VerifyTemplate` is a fully implemented, tested dead capability.**
LOW / low effort / medium value.

`VerifyTemplate` exists in the lima layer (service.go:660-661), the domain interface
(interfaces.go:82), and tests — but **no non-test provider code calls it** (verified).
Meanwhile the `template` attribute uses adoption semantics (null-state → silent no-op),
so a wrong template declaration on an **imported** instance is accepted unchecked
until the instance is later replaced — at which point it rebuilds from the wrong
template. The reference wires `verifyAdoptedTemplate` into Update (warns on image
mismatch, never fails the apply). **Fix**: mirror the reference's Update hook; this
activates code we already wrote and tested.

**A5-L4 — Bare `"already exists"` substring markers for collision detection.**
LOW (latent) / low effort / low value.

The collision matchers (`limactl_instance.go:108`, `limactl_disk.go:84`,
`limactl_network.go:66`) use `isErrorReason(err, ErrXExists, "already exists")` — an
unanchored substring test. Any unrelated stderr containing that phrase during create
gets wrapped as `ErrInstanceExists`/`ErrDiskExists`/`ErrNetworkExists`, and our
diagnostics then actively advise importing a resource that does not exist. The
reference anchors on backticks and documents an observed misclassification (a Lima
2.2.0 concurrent-create SSH-keypair race). **Honest caveat**: in v2.3.1 that race is
lock-guarded and every genuine collision message uses `%#q` backticks, so there is no
live trigger in the tested version — exposure is users on older limactl (we pin a
*max* tested version, not a minimum) and future wording changes. **Fix**: anchor the
markers (one character per marker).

**A5-L5 — Timeout diagnostics lack last-observed state.** LOW / low effort / low value.

The reference's poll.go converts cancellation errors returned from inside `check` (a
Lima command that overran the budget) into a `TimeoutError` carrying operation, wanted
state, and last-observed state. Our `PollLoop` returns such errors raw (poller.go:75-78);
our `PollError` only fires on the normal timeout path and hardcodes `Operation: "poll"`.
Diagnostics-only improvement. **Fix**: wrap in-check cancellation into a richer timeout
error.

### Area 2 — SOLID / KISS / DRY (code quality)

**A2-M1 — Lima wire-format marshalling duplicated between `--set` and YAML paths.**
MEDIUM / medium effort / **high value**.

`setPortForward.MarshalJSON` + `spfSetGuest/spfSetHost/spfSetFlags` (setexpr.go:64-137)
re-implement the exact 13-field wire map already hand-rolled in
`domain.PortForwardShape.MarshalYAML` + `pfSetGuest/pfSetHost/pfSetFlags`
(types.go:468-534): same keys, same omit-when-zero rules. Same duplication for SSH
(types.go:672-700 vs setexpr.go:300-346, 6 identical keys) and networks
(types.go:559-587 vs setexpr.go:361-407). A field added to a domain shape can be wired
into the create/edit YAML document but forgotten in the `--set` expression (or vice
versa), silently diverging config between the two paths — both are Lima wire contracts.
**Fix**: move wire-map construction into `domain` and have setexpr.go marshal it
directly, deleting the `set*`/`toSet*` duplicates (~150 lines).

**A2-M2 — ssh_user/ssh_local_port extraction rule implemented three times.**
MEDIUM / low effort / medium value.

`ApplyInstance` (model.go:144-156) repeats the same business rule found in
`instanceDataSourceFromInstance` (data_source_instance.go:105-117) and
`instanceOutputFromInstance` (data_source_instances.go:164-177), down to near-identical
comments. A change to either rule must be made in three places; missing one makes a
data source disagree with the resource. **Fix**: extract two small shared helpers
(`configSSHUser`, `sshLocalPortValue`) called from all three builders.

**A2-L1 — Five plan-modifier variants with byte-identical bodies.**
LOW / low effort / low value.

`replaceOnRealChangeString/Bool/List/Map/Object` (plan_modifiers.go:35-225) each repeat
the same four-guard logic; the file's own comment admits it. The framework forces one
type per attribute interface, but the body need not be duplicated. **Fix**: extract a
shared predicate (`realChange(state, config)`) so each `PlanModify*` shrinks to the
raw-null guard plus one call.

**A2-L2 — limactl.go mixes four concerns in one file.** LOW / low effort /
low-medium value.

`limactl.go` (now 712 lines after the CI overhaul) holds Controller+Run, lazy version
gating, binary-safety verification, and the whole error-formatting/redaction subsystem
(~280 lines: buildCommandError, logrus parsing, sanitizeStderrLines, commandError type,
secret redaction). The package already splits per-resource files; the error/redaction
subsystem has a distinct reason to change. **Fix**: split into `limactl_errors.go` with
no behavior change.

### Area 1 — Markdown quality (documentation drift)

**A1-M1 — Go version claims stale.** MEDIUM / low effort / medium value.

`README.md:15,177` and `CONTRIBUTING.md:94` claim minimum Go "1.27.4+", but `go.mod:3`
requires `go 1.27.5` and `mise.toml:2` pins `go = "1.27.5"`. A Go 1.27.4 toolchain
cannot build the module. **Fix**: update all three claims to "Go 1.27.5+".

**A1-M2 — README hand-written tables drifted from schema/generated docs.**
MEDIUM / low effort / medium value. (Three aspects, one root cause: README tables are
hand-maintained and not synced with the schema.) (a) Provider Configuration table omits
`default_timeout` and `name_prefix` (real schema attrs, provider.go:88-99); (b)
env-fallback list omits `TF_LIMA_NAME_PREFIX` (envconfig.go:24); (c) Data Sources table
omits the singular `lima_instance` and `lima_disk` data sources (registered
provider.go:259-264, shipped 2026-12-10). **Fix**: add the missing rows to match
templates/index.md.tmpl.

**A1-M3 — AGENTS.md Commands section incomplete.** MEDIUM / low effort / medium value.
The Commands list omits three targets that exist in the Makefile: `compat`,
`compat-update`, `cloc`. (Every command listed does exist — no phantom entries.) **Fix**:
add the three missing targets.

**A1-L1 — AGENTS.md Repo layout omits real top-level dirs.** LOW / low effort / low value.
The layout block omits `scripts/` (compat.sh), `cmd/` (cmd/docgen, invoked by
`make docs`), `internal/docgen/`, and `.github/`. **Fix**: add layout entries.

**A1-L2 — AGENTS.md .gitignore enumeration incomplete.** LOW / low effort / low value.
The "Only … are tracked" list omits `cmd/`, `scripts/`, and `.releaserc.json` (all
whitelisted in .gitignore). **Fix**: update the list.

**A1-L3 — ROADMAP Done entries contradict live workflow status.** LOW / low effort /
low value. Done entries describe compat.yaml/security.yaml as "dormant … activating once
the repo is live", but both workflows now self-describe as "Active: the repository is
published on GitHub" and ROADMAP itself states the repo is live. **Fix**: update the two
entries to reflect active status.

**A1-L4 — README Quick Start has no "not yet published" caveat.** LOW / low effort /
low value. Quick Start uses `source = "motim/lima"` while the registry does not exist yet
(404). Related to A6-M1. **Fix**: add a one-line note (not published; use `make install`/
dev_overrides until publication).

## Discarded findings

### Category A: Test convention misread as universal guardrail

| Finding | Reason discarded |
|---|---|
| Area 3 F1: "AGENTS.md `tf-lima-` prefix guardrail is false now that `name_prefix` is configurable" | The statement sits under **## Test conventions** and is accurate in context: `tf-lima` appears zero times in non-test Go code (only 14 test files + Makefile), and the Makefile `clean_lima`/`inspect_*` targets correctly scope to test resources. The subagent misread a test convention as a production guardrail. |

### Category B: Cosmetic / legitimate state

| Finding | Reason discarded |
|---|---|
| Area 1 F9: "ROADMAP Now/Next/Later sections are empty" | The sections contain italicized "shipped" history notes; an empty Now/Next/Later is a legitimate all-shipped state, not a defect. Restructuring would be cosmetic churn. |

### Category C: Not actionable standalone (folded into another finding)

| Finding | Reason discarded |
|---|---|
| Area 1 Task 5: "go.mod module path `github.com/motim/terraform-provider-lima` does not match remote" | All packages are under `internal/`, so no external `go get` consumption is possible regardless; the only in-module consumer (cmd/docgen) runs from the local checkout. The concern is real but its actionable form is the registry-identity finding A6-M1 (the rename to `motim-io/terraform-provider-lima` makes go.mod + ROADMAP part of the same fix). Folded into A6-M1, not tracked separately. |

### Category D: Reference patterns already covered or design choices (Area 5)

The Area 5 subagents compared ~20 reference patterns and correctly did NOT report them
as gaps (verified equivalents or deliberate design differences): resource/data-source
counts (we have more), harness_test.go (our helpers_test.go is equivalent), plain.go
(ours is more thorough with plan-time warnings), sizes.go ValidateNameForHome (ours uses
resolved LIMA_HOME via `limactl info` — stronger), lifecycle.go degraded-start (our
startInstanceWithTolerance is equivalent), CreateResult.Registered partial-create recovery
(recoverPartialCreate — equivalent), RestartAfterEditError (our recoverAfterFailedRestore
is better — records truthful stopped state), filterToActualChanges (our ImportState records
live values so the scenario doesn't arise), mergeMounts/mergePortForwards (our editListEntries
is equivalent), CheckVersion min/max (ours covers remote hosts), inspect.go status
normalization (equivalent vocabulary), import hints on name collision (serviceErrorHint
covers instance/disk/network), verifyAdoptedTemplate warning-only parity for a rare workflow
(note: A5-L3 tracks wiring the existing VerifyTemplate capability, which is distinct),
sweep_test.go flag-collision (N/A — we don't use plugin-testing sweepers), provider
Configure unknown-value check (defensive UX only). These were not counted as findings.

## Totals

| Metric | Count |
|---|---|
| Raw subagent findings (8 dispatches: Areas 1-3 original; Areas 4,5 each original + re-dispatch; Area 6) | 37 |
| Duplicate findings removed (Area 3 F2/F3/F4 = Area 1 F5/F6/F7; Area 5 re-dispatch release-test = original) | -4 |
| Unique raw findings | 33 |
| Discarded (false positives / not actionable) | -2 (+1 assessment folded into A6-M1) |
| Consolidated (README drift F2/F3/F4 → one finding A1-M2) | -2 |
| **Validated findings** | **29** |
| Validation rate (unique raw → validated) | ~88% |

Breakdown of 29 validated: Area 1 = 7 (A1-M1..M3, A1-L1..L4), Area 2 = 4 (A2-M1..M2,
A2-L1..L2), Area 4 = 7 (A4-C1, A4-M1..M4, A4-L1..L2), Area 5 = 10 (A5-M1..M5, A5-L1..L5),
Area 6 = 1 (A6-M1). Area 3 (guardrails) produced no unique validated findings — its three
non-discarded items duplicate Area 1's, and Tasks 1/2/3/5 (limactl-outside-Controller,
~/.lima writes, lima-vm imports, nolint, composition root) verified CLEAN.

Severity distribution: **1 CRITICAL** (A4-C1), 15 MEDIUM, 13 LOW.

## Executive summary (top 5 by ROI)

1. **A4-C1 — Windows host support is 100% non-functional (CRITICAL/high value).**
   The binary-safety check rejects every `limactl.exe`/`ssh.exe` on Windows because Go
   reports mode 0666 for all regular files there and the perm check is not GOOS-gated.
   The shipped windows/amd64 + windows/arm64 artifacts fail on every operation. Low-effort
   fix (gate the perm check on `runtime.GOOS`), critical value — it determines whether an
   advertised, shipped platform works at all.

2. **A5-M1 — Size handling silently corrupts VM memory on every edit (MEDIUM/high value).**
   `memory = "4GB"` creates 4 GiB but every unrelated edit re-emits `--memory=3.7252903`
   (decimal-vs-binary split), a ~7% silent shrink with no drift detection; the fall-through
   can inflate a value ×2²⁴. A correctness bug in the core instance resource triggered by
   the schema's own documented example. Fix: IEC-only parse + hard rejection (no fall-through).

3. **A6-M1 — Registry identity is wrong and unclaimable (MEDIUM/high value).**
   The documented `source = "motim/lima"` points to a namespace owned by an unrelated
   GitHub user; the repo was renamed to `motim-io/terraform-provider-lima`, so publication
   yields `motim-io/lima`. Every example fails `tofu init` after publication. Low-effort
   fix (main.go, go.mod, README, docs, examples, ROADMAP).

4. **A4-M1 + A4-M2 — Clone path silently drops declared config (MEDIUM/high value).**
   `CloneInstance` skips `applyCreateControls` (protected/autostart lost, with a permanent
   state lie for autostart) and never passes `--set` expressions (all list/object/map
   attributes lost at create). Both are low-effort fixes mirroring the existing
   CreateInstance/EditInstance paths, and both cause silent declared-vs-live divergence.

5. **A5-M2 + A5-M3 — Disk lifecycle robustness (MEDIUM/medium value).**
   `disk delete --force` bypasses Lima's running-instance protection with the existing
   `InUse()` guard unused (data-loss risk on `destroy -target`); and `ApplyDisk`
   canonicalizes size into state, producing perpetual no-op plans that fail when the disk
   is attached to a running instance. Both low-effort fixes using capabilities we already own.
