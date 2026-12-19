# Daily Audit 2026-12-10 — Validated Findings Design

> Audit of the committed state of `dev` @ `2460163` (working tree clean at audit time).
> Method: 6 independent read-only audit areas dispatched as subagents (re-run sequentially
> after an oMLX memory-guard failure on the first parallel attempt), then every raw finding
> re-validated against the committed state (`git show HEAD:` / direct reads; tree clean).
> **Totals: 40 raw → 38 validated (37 from subagents + 1 found during validation) → 3 discarded.**

## Audit metadata

- **Date:** 2026-12-10
- **Audited state:** `dev` @ `2460163` ("chore(repo): auto-update deps, maxTestedLimactlVersion and submodule tags")
- **Submodules:** lima-source `v2.3.1`, reference-provider `v0.1.2`
- **docs-check:** PASS ("docs/ is up to date") — no drift between `docs/` and `templates/` + schema
- **Areas:** 1 = .md quality, 2 = SOLID/KISS/DRY, 3 = guardrails, 4 = gap vs limactl, 5 = gap vs reference provider, 6 = best practices

### Discarded findings (3)

| Raw finding | Reason discarded |
|---|---|
| Area 4 #2 (no singular instance/disk data sources) | Duplicate of Area 5 #1 (F18) — merged; Area 5 #1 is canonical (reference-provider evidence). |
| Area 4 #3 (imported instances inert) | Duplicate of Area 5 #2 (F19) — merged; Area 5 #2 is canonical (import-fidelity evidence). |
| Area 4 #7 (consolidated ROADMAP-Later gaps) | Subsumed: its four schema items are individually covered by F14/F30/F31/F38 with better evidence; the Linux-host item is a ROADMAP Later strategic deferral (ROADMAP.md:79-83), not an actionable defect. |

### ROI ordering rule

Findings are ordered by ROI = value/effort (low=1, medium=2, high=3), descending; ties broken
by severity (CRITICAL > MEDIUM > LOW), then by area number. "low-medium" value/effort is
rounded to the nearest discrete level (medium). No CRITICAL findings were validated.

---

## F01 — [MEDIUM] ROADMAP.md:15-22 — stale "Now" entry: 2026-12-09 audit remediation already implemented

**Description:** The Now section carries "Audit remediation 2026-12-09 — 42 validated findings …
This plan is the first activity agents implement daily: `docs/superpowers/plans/2026-12-09-audit.md`".
All 10 tasks of that plan are implemented (every task maps to a commit: Task 1 → `4525b7a`,
Task 2 → `9ac1f49`, Task 3 → `0205a88`/`7b61830`/`e927355`, Task 4 → `184ef78`, Task 5 →
`e0c9367`/`6769a95`, Task 6 → `96c348e`/`7a3738d`, Task 7 → `3a6bd68`/`bba46e6`, Task 8 →
`5577c2a`/`60aefaa`, Task 9 → `5974298`/`355d113`/`b48d19c`/`f6ee27b`, Task 10 →
`884496c`/`a6a0702`/`16136cc`/`d437b71`, plus `dc583f4`/`2393df6`). Code spot-checks confirm
(`internal/helpers/units.go` ParseSize switch + `errInvalidSizeFormat` default;
`internal/provider/plan_modifiers.go` exists; `attrErrors`/`attrShell` in schemas;
`internal/provider/errors.go` uses `domain.MinLimactlVersion`). The 2026-12-08 audit *was* moved
to Done (`75043e1`); 2026-12-09 was not, and all 87 checkboxes in the plan remain unchecked
(`grep -c '- [x]'` → 0).

**Evidence:** ROADMAP.md:15-22; docs/superpowers/plans/2026-12-09-audit.md (0/87 checked);
git log commits above; ROADMAP.md:116 (Done has 2026-12-08, not 2026-12-09).

**Why it matters:** Now is the daily automation's work queue. A stale entry misdirects agents
into re-implementing finished work.

**Recommendation:** Move the entry to Done with a summary entry (mirroring the 2026-12-08 one)
and annotate the plan as executed (tick its boxes or add an "executed" header note).

**Effort:** low — **Value:** high — **ROI:** 3.0 — **Area:** 1

---

## F02 — [MEDIUM] internal/provider (10 files, 23 sites) — "Provider Not Configured" guard duplicated verbatim 23×

**Description:** An identical 5-line block appears 23 times across resources and data sources:
`if r.client == nil { resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was
not configured."); return }`. The diagnostic summary/detail is a user-facing contract; 23 copies
mean 23 edit points if the wording or behavior ever changes.

**Evidence:** resource_disk.go:61,97,128,187; resource_instance.go:36,97,129,172;
resource_network.go:153,194,226,252; resource_snapshot.go:86,137,195,221,275;
data_source_disks.go:100; data_source_host.go:118; data_source_hosts.go:67;
data_source_instances.go:126; data_source_networks.go:92; data_source_templates.go:120
(grep count verified: 23 non-test occurrences).

**Recommendation:** Extract one helper (e.g. `requireConfiguredClient(client *Client, diags
*diag.Diagnostics) bool` in hostresource.go, alongside the existing
`resolveDataSourceHostServices`) and call it at each site.

**Effort:** low — **Value:** high — **ROI:** 3.0 — **Area:** 2

---

## F03 — [MEDIUM] internal/provider/resource_instance_schema.go:198-207 — `protected`/`running` Optional+Computed without a state-preserving plan modifier → misleading "(known after apply)" on every real update

**Description:** `attrProtected` and `attrRunning` are the only Optional+Computed attributes in
the instance schema without a `Default` or plan modifier. Per the framework
(`MarkComputedNilsAsUnknown` runs when the planned state differs from prior state), whenever any
other attribute changes, these two are marked unknown even though the user never touched them —
plan noise on every real update. Terraform core's `ProposedNew` preserves prior state in the
no-change case, so this is noise, not perpetual churn. The apply side already implements
"preserve when unset" via `knownBool` guards (resource_instance_edit.go:317,431), so the plan
disagrees with the apply behavior. The framework docs explicitly recommend
`UseStateForUnknown()` for computed attributes known not to change during updates.

**Evidence:** resource_instance_schema.go:198-207 (both attributes, no PlanModifiers);
resource_instance_edit.go:317,431 (knownBool preserve semantics); grep confirms
`UseStateForUnknown` appears only at schema lines 379/384 (on_create/on_update).

**Recommendation:** Add `PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}`
to both attributes; add a plan-idempotency test (no plan-idempotency tests exist today).

**Effort:** low (trivial) — **Value:** high — **ROI:** 3.0 — **Area:** 6

---

## F04 — [MEDIUM] ROADMAP.md:53-55 — Later entry `actual_format` contradicts the implemented schema and the file's own Done section

**Description:** Later says "`actual_format` — distinguish requested from actual disk format …
Low value." But `internal/provider/resource_disk.go:438` defines `attrActualFormat` (Computed,
"Format actually stored by Lima (may differ from requested on vz hosts)"), `docs/resources/disk.md`
documents it, and ROADMAP Done (line 122) already claims "disk `actual_format` + `source` import"
(commit `2cb8792`). The feature shipped; the Later entry is obsolete.

**Evidence:** ROADMAP.md:53-55 vs resource_disk.go:438-441, ROADMAP.md:122, commit `2cb8792`.

**Recommendation:** Delete the Later entry.

**Effort:** low — **Value:** medium — **ROI:** 2.0 — **Area:** 1

---

## F05 — [MEDIUM] README.md:147-154 — Provider Configuration table omits the `environment` attribute

**Description:** The README table lists only `limactl_path`, `lima_home`, `ssh_path`, `hosts`,
`timeout_seconds`, `start_timeout_seconds`. The schema has `attrEnvironment`
(provider.go:90, MapAttribute, "Extra environment variables merged into every limactl invocation"),
and templates/index.md.tmpl:102 documents it. The README's env-fallback paragraph mirrors the
template's, but the table row was never added.

**Evidence:** README.md:147-154 (table) vs provider.go:90 and templates/index.md.tmpl:102.

**Recommendation:** Add the `environment` row mirroring templates/index.md.tmpl:102.

**Effort:** low — **Value:** medium — **ROI:** 2.0 — **Area:** 1

---

## F06 — [MEDIUM] templates/index.md.tmpl:87, SECURITY.md:11, CODE_OF_CONDUCT.md:63 — dead external reference (GitHub repo 404)

**Description:** `https://github.com/motim/terraform-provider-lima` returns 404 (verified by
fetch during audit); `git remote -v` is empty. templates/index.md.tmpl:87 links
`examples/multi-host` there (source of generated docs/index.md, so the dead link propagates);
SECURITY.md:11 and CODE_OF_CONDUCT.md:63 point security/abuse reports at a GitHub advisory form
that does not resolve. ROADMAP.md:96-101 says publication is "deferred by operator". Caveat: the
repo may exist but be private (indistinguishable anonymously).

**Evidence:** templates/index.md.tmpl:87; SECURITY.md:11; CODE_OF_CONDUCT.md:63; 404 fetch;
empty `git remote -v`.

**Recommendation:** Either publish the repo, or replace the dead links with a working contact
(e.g. maintainer email in SECURITY.md) / mark them pending publication. Do not fabricate URLs.
Note the dependency in ROADMAP's deferral entry.

**Effort:** low — **Value:** medium — **ROI:** 2.0 — **Area:** 1

---

## F07 — [MEDIUM] AGENTS.md:95 — stale Architecture claim: ConfigRouter "SHA-256 hash" no longer exists (found during validation)

**Description:** AGENTS.md:95 says "ConfigRouter resolves templates → YAML overlay → typed field
merge → SHA-256 hash." No hash exists in the current code: `HashDocument` was removed as orphaned
dead code (`6310634 refactor(helpers): remove orphaned HashDocument helper`); ConfigRouter's
methods are Resolve/ResolveBase/ApplyOverrides/ParseMapping/ToTypedTree/MarshalDeterministic/
ToOrdered/ValidateYAML/resolveTemplate* (config-router.go); there is zero `crypto/` usage in
production code. ROADMAP Done:268 ("YAML render layer — HashDocument() for config hash") is a
historical record (chronological Done section) and needs no change, but the Later `config_hash`
premise ("expose the internally-computed hash") is inaccurate — the hash must be implemented, not
merely exposed (see F14). AGENTS.md is the source of truth for guardrails; a stale Architecture
claim misdirects implementers.

**Evidence:** AGENTS.md:95; git log -S HashDocument → `6310634`; config-router.go method list;
grep `crypto/` in internal/ (non-test) → empty.

**Recommendation:** Update AGENTS.md:95 to drop the hash step (ConfigRouter resolves templates →
YAML overlay → typed field merge → deterministic marshalling), or re-add the hash as part of F14.

**Effort:** low — **Value:** medium — **ROI:** 2.0 — **Area:** 1

---

## F08 — [MEDIUM] internal/lima — ListAll* run→parse→nil-to-empty pattern duplicated 4×

**Description:** `ListAllDisks` (limactl_disk.go:60), `ListAllNetworks` (limactl_network.go:42),
`ListAllInstances` (limactl_instance.go:223), `ListSnapshots` (limactl_snapshot.go:29) are
byte-for-byte the same shape: `Run` → `helpers.ParseJSONLines[T]` → wrap parse error →
nil→empty normalization. The nil→empty normalization and error wrapping are the same invariant
in all four.

**Evidence:** limactl_disk.go:58-72; limactl_network.go:40-54; limactl_instance.go:221-236;
limactl_snapshot.go:27-40 (verified identical shape).

**Recommendation:** One generic controller helper, e.g.
`func listJSONLines[T any](ctx context.Context, label string, args ...string) ([]T, error)`,
called by all four.

**Effort:** low — **Value:** medium — **ROI:** 2.0 — **Area:** 2

---

## F09 — [MEDIUM] internal/provider/resource_instance_schema.go:673-674 + model_decode.go:559-566 — instance `networks` entries: `name` Required but `socket` documented "mutually exclusive with name"; exclusivity enforced nowhere

**Description:** `attrName` uses `requiredString` (Required: true), so every network entry must
carry a name — a socket-only entry (the mode the description implies) is unreachable. Meanwhile
decode sets both fields when present and `domain.InstanceNetwork.MarshalYAML` (domain/types.go:550-556)
emits both `lima:` and `socket:` keys, so a user who sets both gets an invalid Lima config that
only fails at apply. The instance resource implements ModifyPlan but has **no ValidateConfig**
(only disk and network resources do), so nothing cross-checks the pair at plan time.

**Evidence:** resource_instance_schema.go:673-674 (name Required, socket "mutually exclusive");
model_decode.go:559-566 (both set); domain/types.go:550-556 (both emitted); grep ValidateConfig
(absent on instance resource).

**Recommendation:** Make `name` Optional and add a `ValidateConfig` enforcing name/socket
exclusivity (restores the documented capability), or correct the `socket` description to reflect
the real schema. The first option is preferred.

**Effort:** low — **Value:** medium — **ROI:** 2.0 — **Area:** 6

---

## F10 — [MEDIUM] internal/provider/resource_network.go:52-56 — `mode` has no value validator; invalid modes pass validation and fail only at apply

**Description:** `attrMode` has no `Validators`. `validateNetworkModeCombination` (lines 97-130)
treats every non-`bridged` mode as valid (it only requires gateway), so `mode = "foo"` plus a
gateway passes ValidateConfig and reaches `limactl network create --mode foo`, failing at apply.
The disk resource sets the precedent with a value validator (`diskFormatValidator`,
resource_disk.go:344 — the only schema validator in the provider).

**Evidence:** resource_network.go:52-56 (no Validators), :97-130 (combination check);
resource_disk.go:344 (diskFormatValidator precedent).

**Recommendation:** Add a `validator.String` accepting `user-v2|host|shared|bridged`, passing
unknown/derived values through (mirroring diskFormatValidator's unknown handling).

**Effort:** low — **Value:** medium — **ROI:** 2.0 — **Area:** 6

---

## F11 — [LOW] internal/lima — find-by-name filter duplicated 2×

**Description:** `ListDisk` (limactl_disk.go:80-93) and `ListNetwork` (limactl_network.go:63-76)
are identical: call ListAll*, loop `if x.Name == name { return x, nil }`, fall through to
`ErrDiskNotFound`/`ErrNetworkNotFound`. (Instances/snapshots have native CLI filters, so only
these two shapes repeat.)

**Evidence:** limactl_disk.go:80-93; limactl_network.go:63-76 (verified identical).

**Recommendation:** A small generic `findByName[T any](all []T, name string) (T, bool)` or fold
into the helper family from F08.

**Effort:** low — **Value:** medium (low-medium) — **ROI:** 2.0 — **Area:** 2

---

## F12 — [LOW] internal/lima/consts.go:99 + internal/provider/constants.go:220 — `statusRunning = "Running"` defined in two packages

**Description:** `statusRunning = "Running"` in lima/consts.go:99 (used at lima/service.go:837)
and `const statusRunning = "Running"` in provider/constants.go:220 (used at
resource_instance_edit.go:275,394,453; model.go:121; instancereconcile.go:78). `statusStopped`
exists only on the provider side (constants.go:224) — asymmetric ownership of the same wire
vocabulary.

**Evidence:** lima/consts.go:98-99; provider/constants.go:219-224 (verified).

**Recommendation:** The domain package already owns the wire vocabulary Lima speaks (sentinel
errors live there); move `StatusRunning`/`StatusStopped` to `internal/domain` and alias in both
packages, matching how `ErrDiskExists` etc. are handled (lima/types.go:185).

**Effort:** low — **Value:** medium — **ROI:** 2.0 — **Area:** 2

---

## F13 — [LOW] internal/provider/resource_instance_edit.go:234-249 vs 296-311 — identical partial-state recovery block

**Description:** `recoverPartialCreate` and `recoverAfterFailedRestore` both execute the same
4-line invariant — a partially-managed instance is always recorded as stopped:
`model.ID = types.StringValue(qualifyResourceID(...)); model.Running = types.BoolValue(false);
r.refreshInstance(ctx, svc, model); resp.State.Set(ctx, model)`. Only the trailing diagnostic
text differs (both response types expose `.State`/`.Diagnostics` as the same concrete types). If
one block is ever fixed (e.g. refresh semantics), the other must not drift.

**Evidence:** resource_instance_edit.go:234-249, :296-311 (verified identical 4-line invariant).

**Recommendation:** Extract `recordStoppedInstance(ctx, svc, model, name, state *tfsdk.State)`;
keep the distinct diagnostics at each call site.

**Effort:** low — **Value:** medium (low-medium) — **ROI:** 2.0 — **Area:** 2

---

## F14 — [LOW] config_hash not exposed; no hash is computed internally (ROADMAP premise inaccurate)

**Description:** The reference provider exposes a computed `config_hash` making config drift
visible (reference models.go:57). We do not: no `config_hash`/`ConfigHash` in internal/provider,
and — contrary to the ROADMAP Later premise ("expose the internally-computed hash") and
AGENTS.md:95 — no hash is computed internally at all (HashDocument removed in `6310634`; zero
`crypto/` usage; ConfigRouter only does deterministic marshalling, MarshalDeterministic at
config-router.go:499). The finding is therefore: implement SHA-256 over the resolved
deterministic config and expose it as a computed `config_hash` on `lima_instance`.

**Evidence:** reference-provider/internal/provider/models.go:57 (ConfigHash); grep config_hash in
internal/provider → empty; git log -S HashDocument → `6310634`; config-router.go:499.

**Recommendation:** Add SHA-256 hashing of the resolved deterministic config in ConfigRouter and
expose `config_hash` as a Computed attribute on `lima_instance` (also fixes F07's stale claim by
making the hash real again).

**Effort:** low — **Value:** medium — **ROI:** 2.0 — **Area:** 5 — **ROADMAP:** Later (config_hash)

---

## F15 — [LOW] internal/provider/resource_disk.go:254-278 + internal/helpers/units.go:16 — disk size `0GiB` accepted at plan time

**Description:** `sizePattern` is `^(\d+(?:\.\d+)?)\s*(...)$` — `\d+` matches `"0"`, so
`ParseSize("0GiB")` returns `0, nil`. `diskCreateInputFromModel` checks `model.Size.IsNull()` but
never `sizeBytes <= 0`, so `size = "0GiB"` reaches `limactl disk create --size=0` at apply.
Negative sizes are rejected by the regex, but zero is not. (`growOnlySize` blocks shrink-to-zero
on update, but on create there is no prior size.)

**Evidence:** units.go:16 (sizePattern), :24-37 (ParseSize); resource_disk.go:254-278
(diskCreateInputFromModel, no <=0 guard).

**Recommendation:** Reject `sizeBytes <= 0` in `diskCreateInputFromModel` (or a plan-time check)
with a clear "size must be positive" message.

**Effort:** low (trivial) — **Value:** medium (low-medium) — **ROI:** 2.0 — **Area:** 6

---

## F16 — [LOW] internal/provider/resource_snapshot.go:120-127 — a snapshot created but unresolvable is orphaned, and the diagnostic does not say so

**Description:** If `CreateSnapshot` succeeds but `FindSnapshotByTag` fails (tag ambiguity via
`domain.ErrSnapshotTagAmbiguous`, or a transient list failure), the snapshot exists in Lima but is
never recorded in state, and the diagnostic ("Unable to Read Created Snapshot") never mentions the
orphan or the cleanup command. A re-apply creates a *second* snapshot, compounding the leak. The
instance resource has the analogous recovery pattern (`recoverPartialCreate`) because its ID is
user-chosen; a snapshot ID is Lima-assigned, so state recovery is not straightforward — but the
diagnostic should name the orphan and `limactl snapshot delete` as the remedy.

**Evidence:** resource_snapshot.go:112-132 (CreateSnapshot → FindSnapshotByTag → bare error, no
orphan mention).

**Recommendation:** Extend the error detail to state that the snapshot was created and how to
remove it manually.

**Effort:** low (trivial) — **Value:** medium (low-medium) — **ROI:** 2.0 — **Area:** 6

---

## F17 — [MEDIUM] internal/lima/limactl_instance.go:17-34 — plan/create-time validation is local-only; Lima's authoritative `limactl validate` is never invoked

**Description:** `validateYAMLConfig` only does YAML parse + `configuresAnything` + `hasImages`.
Lima ships an authoritative validator: top-level `limactl validate` (= `template validate` running
full `limayaml.Load` + `limayaml.Validate` + `driverutil.ResolveVMType`, accepting `--fill` and
`--set/--param`; external/lima-source/cmd/limactl/template.go:48-52, :262-316; registered
main.go:319). Invalid vm_type/arch/provisioning configs currently surface only at apply time.

**Evidence:** limactl_instance.go:17-34 (validateYAMLConfig); external/lima-source/cmd/limactl/
template.go:48-52,262-316; main.go:319.

**Recommendation:** Run `limactl validate` (or the equivalent via `template copy --fill`) at plan
time for the resolved config; add `KnownValue` warnings for vm_type/arch/mode.

**Effort:** medium — **Value:** high — **ROI:** 1.5 — **Area:** 4 — **ROADMAP:** Next (Plan-time
validators) + Cross-attribute validation suite

---

## F18 — [MEDIUM] internal/provider/provider.go:223-244 — no singular `lima_instance`/`lima_disk` data sources

**Description:** Only plural data sources exist (`lima_instances`, `lima_disks`, `lima_networks`,
`lima_hosts`, `lima_templates`, `lima_host`). The reference provider ships singular `lima_instance`
(instance_data_source.go:32) and `lima_disk` (disk_data_source.go:31) lookups by name; limactl
also supports single lookups natively (`list [INSTANCE]...` list.go:51; `disk list NAME`
disk.go:148,177-185; `network list NAME` network.go:73,96-108). A single-object read forces
filtering a whole list.

**Evidence:** provider.go:223-244 (registrations); reference instance_data_source.go:32,
disk_data_source.go:31; lima-source list.go:51, disk.go:148, network.go:73.

**Recommendation:** Add `lima_instance`/`lima_disk` data sources keyed by `<host>/<name>`,
reusing the existing list read path.

**Effort:** medium — **Value:** high — **ROI:** 1.5 — **Area:** 5 — **ROADMAP:** Next (Singular
data sources)

---

## F19 — [MEDIUM] internal/provider/resource_instance.go:195-200 — imported instances are inert (ImportState sets only id/host/name)

**Description:** `ImportState` delegates to `importHostQualifiedName`, setting only id/host/name;
all other attributes stay unknown → noisy first plan, and any typed attribute then diffs and forces
replacement. limactl `list --json` already returns everything needed (status, cpus, memory, disk,
protected, vmType, arch…). The reference provider's import records everything Lima reports
(instance_resource.go:857+, `Service.Get` then populate) so plans are clean afterwards.

**Evidence:** resource_instance.go:195-200 (ImportState → importHostQualifiedName); reference
instance_resource.go:857-882 (full read on import).

**Recommendation:** On import, read the live instance and populate observed/computed attributes
(leave adoptable desired attrs null, per reference adoption semantics).

**Effort:** medium — **Value:** high — **ROI:** 1.5 — **Area:** 5 — **ROADMAP:** Next (Richer
import)

---

## F20 — [MEDIUM] internal/lima rename fully implemented but never called by the provider; `name` is RequiresReplace

**Description:** `RenameInstance` exists in Controller (limactl_instance.go:157-162), Service
(service.go:412-420) and the domain interface (interfaces.go:39), but no provider code calls it;
`attrName` is `Required` + `RequiresReplace` (resource_instance_schema.go:38-42), so a rename
forces destroy+recreate of the VM. limactl supports `rename OLDINST NEWINST`
(external/lima-source/cmd/limactl/clone.go:45; main.go:217).

**Evidence:** limactl_instance.go:157-162; service.go:412-420; interfaces.go:39;
resource_instance_schema.go:38-42 (RequiresReplace); grep Rename in internal/provider → none.

**Recommendation:** Wire rename into Update via an `IsNameChanged()` plan modifier.

**Effort:** medium — **Value:** medium — **ROI:** 1.0 — **Area:** 4 — **ROADMAP:** Next (Instance
rename)

---

## F21 — [LOW] README.md:201, CONTRIBUTING.md:113 — `make clean` description incomplete

**Description:** Both say "Full clean (bin + Lima test artifacts)", but Makefile:229 is
`clean: clean_bin clean_lima clean_coverage clean_cache clean_misc` (also removes coverage files,
test cache, `*.test`, `.superpowers/`). AGENTS.md:53 is accurate.

**Evidence:** README.md:201; CONTRIBUTING.md:113; Makefile:229.

**Recommendation:** Align wording with AGENTS.md ("bin + Lima resources + coverage + cache + misc").

**Effort:** low — **Value:** low — **ROI:** 1.0 — **Area:** 1

---

## F22 — [LOW] ROADMAP.md:44-45 — inaccurate claim: "today only list data sources exist"

**Description:** The Next entry "Singular data sources — `lima_instance` and `lima_disk` (lookup by
name); today only list data sources exist" is inaccurate: `lima_host` is a singular data source
(internal/provider/data_source_host.go, docs/data-sources/host.md). The intent (no singular
instance/disk lookup) is correct.

**Evidence:** ROADMAP.md:44-45; data_source_host.go exists.

**Recommendation:** Reword to "no singular lookup for instances/disks today".

**Effort:** low — **Value:** low — **ROI:** 1.0 — **Area:** 1

---

## F23 — [LOW] AGENTS.md:87 — language guardrail contradicts repo practice

**Description:** AGENTS.md:87 ("## Commit conventions") says "**Language**: English only — no
Portuguese or any other language in code, docs, or messages." But superpowers artifacts are in
Portuguese (docs/superpowers/plans/2026-12-09-audit.md:5 "Goal: Remediar os 42 achados validados…";
the 2026-12-08 plan and 2026-12-09 spec likewise) and examples carry Portuguese comments
(examples/basic/main.tf). All commit messages are English, so the rule holds under its natural
reading (it sits in "## Commit conventions"), but as written it bans Portuguese in "code, docs" too.

**Evidence:** AGENTS.md:87; docs/superpowers/plans/2026-12-09-audit.md:5 (Portuguese);
examples/basic/main.tf (Portuguese comments).

**Recommendation:** Clarify scope (e.g. "commit messages and user-facing docs; internal audit
artifacts under docs/superpowers/ exempt") or enforce translation. New artifacts produced under
this audit are written in English.

**Effort:** low — **Value:** low — **ROI:** 1.0 — **Area:** 1

---

## F24 — [LOW] internal/provider/resource_instance_edit.go:98-113 vs 116-131 — execLifecycleOnCreate/Update near-identical

**Description:** The two functions differ only in `lc.OnCreate` vs `lc.OnUpdate` and the message
wording ("Instance created but on_create command failed" vs "Instance updated but on_update
command failed"). Both take response types whose `Diagnostics` field is the same concrete type
(`tfsdk.Diagnostics`), so a shared helper is not blocked by the framework.

**Evidence:** resource_instance_edit.go:96-131 (verified near-identical).

**Recommendation:** One helper taking `(ctx, svc, name, command, verb string, diags
*tfsdk.Diagnostics)`; the two callers pass the field and wording.

**Effort:** low — **Value:** low — **ROI:** 1.0 — **Area:** 2

---

## F25 — [LOW] internal/helpers/units.go — file mixes size utilities with generic utilities (SRP)

**Description:** Lines 24-187 are byte-size logic (ParseSize, bytesForUnit, isIECUnit, iecBytes,
scaledBytes, decimalBytes, FormatSize, GiBFlagValue); lines 204-278 are unrelated generic helpers
(DeepCopy, FilterZeroValues, IsZero, SortedMap). All are used (verified by grep), so this is
organization, not dead code.

**Evidence:** units.go function list (grep '^func'): size funcs :24-187, generic funcs :204-260.

**Recommendation:** Split the generic helpers into `internal/helpers/generic.go`; keep units.go
about sizes. No API change needed.

**Effort:** low — **Value:** low — **ROI:** 1.0 — **Area:** 2

---

## F26 — [LOW] internal/provider/model_decode.go — FromList skeleton duplicated ~10×

**Description:** `ImagesFromList`:14, `AdditionalDisksFromList`:143, `MountsFromList`:180,
`firmwareImagesFromList`:281, `ProvisionFromList`:362, `ProbesFromList`:430,
`PortForwardsFromList`:464, `CopyToHostFromList`:515, `NetworksFromList`:543,
`FileImageSliceFromList`:969 all repeat: `IsNull()/IsUnknown()` → `list.Elements()` →
`make([]T, 0, len(elements))` → per-element `element.(types.Object)` assertion with null/unknown
error → `obj.Attributes()` → decode → append. (`elements := list.Elements()` appears 12× in the
file.)

**Evidence:** model_decode.go (grep `list.Elements()` → 12; FromList function list).

**Recommendation:** A generic `decodeObjectList[T any](list types.List, missingErr error, decode
func(types.Object) (T, error)) ([]T, error)` holding the skeleton; each function keeps only its
per-element decode body.

**Effort:** medium — **Value:** medium (low-medium) — **ROI:** 1.0 — **Area:** 2

---

## F27 — [LOW] Makefile:232-244 — `inspect_*` targets parse human-oriented CLI tables

**Description:** `inspect_instance` runs `limactl list | grep -E 'tf-lima-|NAME'`,
`inspect_disk` runs `limactl disk list | grep …`, `inspect_network` runs `limactl network list |
grep …`. This is dev-only shell convenience (not provider runtime code), but it is table parsing
and will silently break if Lima changes its table format — contrary to the spirit of the
"machine-readable forms" guardrail.

**Evidence:** Makefile:232-244 (verified).

**Recommendation:** Switch to the JSON forms the provider itself uses (`limactl list --json`,
`limactl disk list --json`, `limactl network list --json`) with `jq` (add jq to Brewfile if
needed) or a small Go/python one-liner.

**Effort:** low — **Value:** low — **ROI:** 1.0 — **Area:** 3

---

## F28 — [LOW] internal/lima/limactl_instance.go:137-148 — `autostart enable --user` not exposed

**Description:** v2.3.1 supports `--user` ("macOS username to run the instance as when
--condition=boot (default: $USER)"; external/lima-source/cmd/limactl/autostart.go:33-36); we pass
only `--condition`/`--keep-alive`, so `condition=boot` always runs as `$USER`.

**Evidence:** limactl_instance.go:137-148 (EnableAutostart); autostart.go:33-36 (`--user` flag).

**Recommendation:** Add an optional `autostart_user` attribute (macOS-only, relevant when
`autostart_condition = "boot"`).

**Effort:** low — **Value:** low — **ROI:** 1.0 — **Area:** 4 — no ROADMAP entry (new)

---

## F29 — [LOW] internal/lima/limactl_disk.go:57-59 + limactl_network.go:39-41 — comments claim "no name filter", but v2.3.1 accepts positional name args

**Description:** Comments say "Lima disk/network list has no name filter", but v2.3.1 **does**
accept positional name arguments (`disk.go:148` `cobra.ArbitraryArgs` + `nameMatches` at
:155,177-185; `network.go:73,96-108`). We list everything and filter in Go — behaviorally
equivalent, but the comments are wrong and we do more CLI work than needed.

**Evidence:** limactl_disk.go:57-59, :78-79; limactl_network.go:39-41, :60-62; lima-source
disk.go:148,155,179; network.go:73,99.

**Recommendation:** Correct the comments or pass the name to the CLI.

**Effort:** low — **Value:** low — **ROI:** 1.0 — **Area:** 4 — no ROADMAP entry (new)

---

## F30 — [LOW] Normalized status vocabulary missing (status is raw Lima vocabulary)

**Description:** `status` is the raw Lima value (`"Running"`/`"Stopped"`); there is no normalized
running/stopped/creating/broken/unknown vocabulary and no broken-state handling. The reference
provider normalizes (`internal/lima/inspect.go:22-39`: StatusRunning/Stopped/Creating/Broken/
Unknown) and keeps the raw string in `raw_status` (models.go:63), aborting polling waits on
`broken`.

**Evidence:** provider/constants.go:219-224 (raw values); reference inspect.go:22-39,
models.go:63.

**Recommendation:** Add a `NormalizeStatus` mapping + `raw_status` attribute; abort polling waits
on `broken`.

**Effort:** medium — **Value:** medium — **ROI:** 1.0 — **Area:** 5 — **ROADMAP:** Later
(Normalized status vocabulary)

---

## F31 — [LOW] No per-resource `timeouts` blocks

**Description:** Only provider-wide `timeout_seconds`/`start_timeout_seconds` exist
(provider.go:78-85). The reference provider has a per-resource `timeouts` block (create/update/
delete/read) on every resource and data source, plus a provider-level `default_timeout` override
(disk_resource.go:82; provider.go:155; terraform-plugin-framework-timeouts).

**Evidence:** provider.go:78-85; reference disk_resource.go:82, provider.go:155.

**Recommendation:** Add a `timeouts` block to resources/DSs and a provider default override.

**Effort:** medium — **Value:** medium (low-medium) — **ROI:** 1.0 — **Area:** 5 — **ROADMAP:**
Later (Per-resource timeouts)

---

## F32 — [LOW] No range validation on instance integer attributes; negative/oversized values reach Lima at apply

**Description:** `attrCPUs` (Int64Attribute, no validators), `attrGuestPort`/`attrHostPort`
(`optionalInt`), `attrMetric` (`optionalInt`) — there is no `Int64Validator` anywhere in the
provider, and `errNegativeValue` (errors.go:51) is used only in envconfig.go (provider config),
never for resource attributes. Port ranges validate element count only (model_decode.go:886:
`len(values) != portForwardRangeElementCount`), not values — negative ports, ports > 65535, and
start > end all pass. `cpus = -1` or `guest_port = 99999` sails through plan and validate.

**Evidence:** grep Int64Validator in internal/provider (non-test) → none; errors.go:51;
model_decode.go:880-891.

**Recommendation:** Add `Int64Validator`s (e.g. `cpus` ≥ 1, ports 1-65535) and a range-order check
in decode or `ValidateConfig`. The negative-value precedent already exists in envconfig.go.

**Effort:** medium (small-medium) — **Value:** medium — **ROI:** 1.0 — **Area:** 6 — **ROADMAP:**
Next (Plan-time validators) overlap

---

## F33 — [LOW] internal/lima/service.go:216-217 — version-constant parse errors ignored

**Description:** `minVer, _ := versionFactory.Parse(minLimactlVersion)` /
`maxVer, _ := versionFactory.Parse(maxTestedLimactlVersion)`. `Parse` returns
`GoVersion{parser: nil}` on error (abi/go-version.go:45), and `LessThan`/`GreaterThan`/`Original`
dereference `g.parser` unconditionally. The constants are valid semver today, so this is latent —
but if `minLimactlVersion`/`maxTestedLimactlVersion` (consts.go:21,24) is ever edited to a
malformed value, the provider panics on the first version comparison instead of failing loudly at
construction.

**Evidence:** service.go:216-217 (verified `_` ignores).

**Recommendation:** Handle the error — panic with a descriptive message (these are compile-time
constants; a panic signals a programming error) or return the error from `newDefaultController`.

**Effort:** low (trivial) — **Value:** low — **ROI:** 1.0 — **Area:** 6

---

## F34 — [LOW] internal/lima/service.go:260 — `NewConfigRouter` error ignored

**Description:** `configRouter, _ := NewConfigRouter(optsConfigRouter)`. `NewConfigRouter` only
fails when `YAML == nil` or `Controller == nil` (config-router.go:46-52), both set one line above
— so it cannot fail today. Silently dropping a constructor error is a latent trap if the options
wiring changes.

**Evidence:** service.go:260 (verified `_` ignore); config-router.go:46-52.

**Recommendation:** Handle the error (panic with a message, same rationale as F33 — wiring code,
not a user-facing path).

**Effort:** low (trivial) — **Value:** low — **ROI:** 1.0 — **Area:** 6

---

## F35 — [LOW] internal/provider/resource_instance_template.go:50-62 — `ModifyPlan` silently swallows service errors

**Description:** `ForHost` failure and `services.Host.Info` failure both `return` without a
diagnostic. The doc comment justifies skipping on "unreadable inputs", but a broken limactl or
unreachable SSH host silently drops template validation rather than surfacing it. Create/Read
still fail, so this is plan-time-only degradation, but the user gets no signal that validation was
skipped.

**Evidence:** resource_instance_template.go:45-62 (verified bare returns).

**Recommendation:** Add a warning diagnostic when the service call fails, or tighten the comment
to state the swallow explicitly.

**Effort:** low (trivial) — **Value:** low — **ROI:** 1.0 — **Area:** 6

---

## F36 — [LOW] internal/provider/hosts.go:37-67 — `validateHost` does not reject whitespace or characters that break SSH targets / resource IDs

**Description:** The checks cover empty, reserved `local`, `/`, required host, `user@host`
conflict, and port range — but a name like `"my host"` or one containing `:` passes and produces
a confusing SSH failure at apply (host names become part of the `<host>/<name>` resource ID and
SSH targets).

**Evidence:** hosts.go:35-70 (verified check list; no whitespace/colon check).

**Recommendation:** Reject whitespace and characters with special meaning in SSH targets (space,
colon; `@` is partially covered by the user-conflict check).

**Effort:** low (trivial) — **Value:** low — **ROI:** 1.0 — **Area:** 6

---

## F37 — [LOW] internal/provider/resource_instance_schema.go:376-385 — `UseStateForUnknown` on Optional-only attributes is dead code

**Description:** `attrOnCreate`/`attrOnUpdate` are `Optional: true` only (inside an Optional-only
`SingleNestedAttribute`), yet carry `stringplanmodifier.UseStateForUnknown()`. For Optional-only
attributes a null config plans as null (known), and the modifier returns early unless
`PlanValue.IsUnknown()`; when the parent block is unknown the modifier also returns early on
`ConfigValue.IsUnknown()`. In every reachable case the modifier is a no-op — harmless, but it
signals Optional+Computed intent that the schema does not have.

**Evidence:** resource_instance_schema.go:372-390 (Optional-only + modifier).

**Recommendation:** Remove the modifiers, or make the attributes Optional+Computed if
"preserve once set" is genuinely intended (it is not, for run-once lifecycle commands).

**Effort:** low (trivial) — **Value:** low — **ROI:** 1.0 — **Area:** 6

---

## F38 — [LOW] No provider-level `name_prefix`

**Description:** The reference provider supports a provider-level `name_prefix` (validated,
stripped on import) prepended to instance names (provider.go:48-49 EnvNamePrefix, :89-90
NamePrefix); we lack it. `Controller.NamePrefix` exists (limactl.go:58-59) but Service hardcodes
`""` (service.go:228) and the provider exposes nothing.

**Evidence:** reference provider.go:48-49,89-90; limactl.go:58-59; service.go:228 (NamePrefix: "").

**Recommendation:** Add a `name_prefix` provider attribute + env fallback, validate, apply to
instance names (not disks), strip on import.

**Effort:** medium — **Value:** low — **ROI:** 0.5 — **Area:** 5 — **ROADMAP:** Later (name_prefix)

---

## Coverage check

38 validated findings (F01–F38). Each maps to exactly one section above and to at least one task
in `docs/superpowers/plans/2026-12-10-audit.md` (see the plan's coverage table). No validated
finding is left out.