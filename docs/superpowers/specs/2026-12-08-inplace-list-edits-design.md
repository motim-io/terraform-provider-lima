# Design: in-place edits for `mounts`, `port_forwards`, `additional_disks` + drift reconciliation

Date: 2026-12-08 (rev. 2 — builder-check corrections)
Status: proposed
Roadmap: Next → first item ("In-place edits for `mounts`, `port_forwards`, `additional_disks`")

## Intent

Today `mounts`, `port_forwards`, and `additional_disks` are `RequiresReplace`:
any change destroys and recreates the VM (mounts stop working mid-apply, SSH
address may change, provisioning re-runs). Lima can change all three in place
via `limactl edit --set` (yq expressions); this feature wires that path and
adds **drift reconciliation** in Read so changes made outside Terraform flow
back into state and surface as ordinary plan diffs.

The two ship together (per roadmap): in-place edits without drift detection
would hide hand edits; drift detection without in-place edits would report
diffs that can only be fixed by destroying the VM.

## Goals

- Changing any of the three attributes updates the instance in place
  (stop → edit → restore power state), never replacing it.
- Edits preserve the entries Lima's template machinery contributed (the
  edited instance ends up equivalent to a fresh `limactl create` with the
  same config — proven by an equivalence acceptance test).
- Read reconciles declared entries against the live instance config;
  divergence flows into state so the next plan shows the diff.
- Unit coverage 100% for new code; acceptance tests prove the round trip
  against real Lima 2.3.0.

## Non-goals

- Other `RequiresReplace` attributes (`provision`, `env`, `firmware`,
  `containerd`, `probes`, `images`, …) stay replacement-only.
- Creating `[]`-means-clear semantics at create time (today `[]` ≡ null at
  create because `filterZeroValues` drops zero-length slices). Follow-up
  candidate; this batch only makes edit behave consistently with it.
- Data-source drift reporting; resources only.
- Reimplementing Lima's `FillDefault` for normalization; comparison works on
  declared fields only (see reconciliation contract).

## Constraints

- Provider imports only `internal/domain`; CLI interaction flows through
  `Controller` → `Service`. The `--set` expression builder lives in
  `internal/lima`.
- Never write to `~/.lima/` directly.
- No `//nolint:`; `make lint` green; `golangci-lint` v2 (~80 linters).
- Backward compatible: schema shape unchanged (only plan modifiers removed),
  no state upgrade.

## Approaches considered

1. **Per-entry reconciliation of declared entries + template-entry
   preservation on edit (chosen).** Live config is Lima's *defaulted,
   template-merged* config, so only declared entries can be compared
   meaningfully, and `--set` (which replaces the whole list and does not
   re-run template merging) must carry template contributions across
   explicitly. This is what the reference provider does (`mergeMounts`,
   `mergePortForwards`, plus a no-op-edit guard), verified against Lima
   2.2/2.3.
2. **Whole-list reconciliation (rev. 1, rejected by evidence).**
   `inst.Config` is post-`FillDefault`: `writable` nil→false, `mountPoint`
   defaults to `location`, mounts sharing a `mountPoint` are merged into one
   entry (list shrinks), `location` is cleaned/tilde-expanded, port forwards
   gain `proto="any"` and default IPs, plain mode nils `Mounts`. Whole-list
   comparison would write defaults into state → perpetual diffs on every
   plan for any instance with mounts. Not viable.
3. **Full-config re-render on edit.** Rejected: `limactl edit` accepts only
   override flags and `--set` expressions, not a whole document; writing the
   instance YAML directly is prohibited.

## Grounding facts (verified against Lima v2.3.0 source + reference provider)

- `limactl edit --set` exists: `StringArray`, repeatable
  (`editflags.RegisterSetAndParam`). Pure assignment expressions are
  unaffected by Lima's yq restrictions (`env`, `load`, `system` only).
- **Template entries coexist with declared ones.** Our
  `resolveLimaTemplate` emits only `base: [{url}]` + `images`; Lima's
  `limatmpl.Embed` merges base templates' lists at create time
  (`_default/mounts.yaml` contributes `mounts: [{location: "~"}]`;
  `combineListEntries` merges additionalDisks by **name**, mounts by
  **location**). The stored `lima.yaml` = declared + template entries, and
  base merging does **not** re-run on edit (reference CLI contract §12.8).
  So `--set .mounts = <declared only>` would silently drop `~`.
- **`inst.Config` is Lima's defaulted config** (`store.Inspect` →
  `limayaml.Load` → `FillDefault`): `defaults.go` sets `writable` false when
  nil (line ~840), fills 9p/sshfs defaults, merges mounts by `mountPoint`
  (lines ~735–816), cleans/tilde-expands `location`, and
  `fixUpForPlainMode` nils `Mounts` and drops non-static port forwards
  (lines ~966–967).
- **`[]` ≡ null at create**: `ToTypedTree` → `filterZeroValues` →
  `helpers.IsZero` treats zero-length slices as zero; `omitempty` YAML tags
  would drop them anyway.
- Reference provider: `mergeMounts`/`mergePortForwards` (lifecycle.go
  ~643/~721) carry template entries across, matching previous declared
  entries by **location alone** (Lima's own mount identity); additionalDisks
  are set directly there; a `sameMounts(merged, live)` guard skips no-op
  edits; equivalence test `TestAccInstanceMountChangeMatchesFreshCreate`.
- Lima JSON field names (for the config view and `--set` payloads):
  mounts `location`/`mountPoint`/`writable`/`sshfs`/`9p`/`virtiofs`;
  portForwards `guestIPMustBeZero`/`guestIP`/`guestPort`/`guestPortRange`/
  `guestSocket`/`hostIP`/`hostPort`/`hostPortRange`/`hostSocket`/`proto`/
  `reverse`/`ignore`; disks `name`/`format`/`fsType`/`fsArgs`/`mount`/
  `mountPoint` (identical to our `domain.AdditionalDisk` json tags).
- The stop → edit → restore flow already exists (`applyEdit`,
  `stopForEdit`, `restoreRunning`); `Controller.EditInstance` already appends
  `resolved.OverrideFlags` and `--tty=false`. `ResolvedConfig` (domain) is
  the natural home for `SetExpressions`.

## List semantics (null vs empty)

`null` and `[]` are equivalent: **"no declared entries"**.

| Phase | null | [] |
|---|---|---|
| Create (today, unchanged) | template entries preserved | same (filterZeroValues quirk, now treated as intentional) |
| Edit | declared entries cleared, template contributions preserved | same |
| Unchanged list | no `--set` (no-op guard) | no `--set` |
| Reconciliation | skipped (nothing declared) | skipped |

Edit semantics per list: plan list non-empty → `--set`
(new declared entries + preserved template entries); plan null or `[]` →
`--set` with preserved entries only (clears declared, keeps template);
plan equal to state → no `--set`.

## Design

### 1. Schema (provider)

`attrMounts`, `attrPortForwards`, `attrAdditionalDisks` switch from
`nestedListReplaceAttr` to the existing `nestedListAttr` helper (no plan
modifiers). Descriptions updated: in-place editability, null/`[]` semantics,
template-entry preservation, drift behavior. Docs regenerate from schema
(`make docs`); there is no per-resource narrative template.

### 2. Domain contract

- `InstanceConfigView` gains `Mounts`, `PortForwards`, `AdditionalDisks`
  as JSON-tagged view types mirroring Lima's json names (pointer fields
  where Lima uses pointers; `guestIP`/`hostIP` as strings). This is the
  parse target for `inst.Config` in both edit preservation and Read
  reconciliation — provider-side, no `internal/lima` import.
- `ResolvedConfig` gains `SetExpressions []string`.

### 3. Edit path (provider computes, lima marshals)

Provider side (Update):

- `instanceEditChanged` adds the three lists. Null vs `[]` are equivalent
  (compare effective declared entries: both empty → no change).
- Before stopping, inspect the live instance once (`ListInstance`) and
  compute, per changed list:
  - `previous` = state declared list (domain shapes);
  - `preserved` = live entries whose identity does not match any previous
    declared entry (mounts: normalized location; disks: name; port
    forwards: guestSocket if set else guestPort);
  - `final` = plan declared entries + preserved (declared first, matching
    `limactl create` order);
  - no-op guard: if `final` equals the live resolved list (normalized
    comparison), drop the list from the edit;
  - if nothing remains to edit (lists and scalars), skip the edit entirely
    — no stop/edit/restore cycle.
- `editConfigFromPlan` carries the final lists (nil → no `--set`).

Lima side:

- `ConfigRouter.Resolve` builds `SetExpressions` from non-nil cfg lists:
  one `.<field> = <json>` per field, JSON rendered with `encoding/json`
  from JSON-tagged intermediate shapes (domain shapes are YAML-tagged and
  must not be marshalled directly). Nested options (`sshfs`, `9p`,
  `virtiofs`) map 1:1.
- `Controller.EditInstance` appends `--set <expr>` for each expression
  after the override flags, before the name.

Plain mode: skip mounts/port-forwards `--set` (Lima nils them in plain
mode; emitting would churn). Additional disks still edit (not nil-ed).

### 4. Drift reconciliation (provider Read)

New helper invoked after `ApplyInstance`, per list:

- Skip when: state value null/unknown or empty; instance status not
  `Running`/`Stopped`; `plain` is true (mounts/port-forwards) or config
  fails to parse (state stays; Read must not fail).
- For each declared entry: find the live entry by identity;
  - not found → entry removed externally → drop from state list (plan
    re-adds it);
  - found → compare **only declared fields** (null stays null — Lima
    defaults must not leak into state); any difference → update the state
    entry's field from the live value.
- Live entries that are not declared (template contributions) are ignored.
- Write the reconciled list back into state.

Tolerance rules (comparison normalization):

- Locations/mount points: tilde-expand + `filepath.Clean` both sides before
  comparing (Lima does the same at load). Entries whose declared location
  contains Go template expressions (`{{`) are skipped — Lima executes them
  and the comparison is unreliable.
- `mountPoint` declared null → keep null (live default = location).
- Bool/enum fields declared null → keep null (Lima fills defaults).
- Nested option blocks (`sshfs`, `9p`, `virtiofs`) declared null → keep
  null; declared → compare only the declared sub-fields.
- Port-forward ranges: compare declared single ports only (Lima expands
  ranges).

The exact per-field table is validated against Lima 2.3.0 in acceptance
tests; rules above are the contract.

### 5. Tests

Unit:

- `--set` expression builder: nil vs empty vs populated, JSON escaping of
  quotes/spaces/unicode in mount locations, nested options, multiple lists.
- Preservation merge: previous-entry matching by identity, preserved order,
  no-op guard, null/`[]` equivalence in `instanceEditChanged`.
- Reconciliation rules (table-driven): equal → no write; declared-field
  drift → state updated; entry removed externally → dropped; undeclared
  live entries ignored; null fields stay null; status gating; plain-mode
  skip; parse-failure skip.
- Schema: no RequiresReplace on the three attributes.

Acceptance (real Lima 2.3.0):

- Create with declared mounts (plus template `~`), edit in place → instance
  not replaced (same dir/ID), live config = new declared + `~` preserved.
- **Equivalence guard**: edited instance's mounts equal a fresh create's
  mounts with the same config (reference's
  `TestAccInstanceMountChangeMatchesFreshCreate` pattern).
- Port forwards and additional disks edited in place (disks need a
  `lima_disk` resource in the test).
- External drift via hand `limactl edit --set` → refresh → state reflects
  live → plan shows the diff.
- `[]` clears declared entries, preserves template contributions.
- No-op edit (config already applied by hand) skips stop/edit/restore.

### 6. ROADMAP

Move the item from **Next** to **Done** (top) when the batch lands.

## Left to the builder

- Exact view-type names/placement in domain; intermediate JSON shape types
  and file placement in `internal/lima`.
- Where preservation/reconciliation helpers live (model.go vs new file).
- How the pre-stop inspect threads through `applyEdit` without re-listing.
- Final tolerance-table wording per field, validated in acceptance tests.
- Error-message wording (existing edit error paths apply).

## Out of scope (explicit)

- Any other roadmap item (template discovery, rename, validators, …).
- `[]`-means-clear at create time (follow-up candidate).
- Terraform-vs-tofu CI matrix; Linux support wording.