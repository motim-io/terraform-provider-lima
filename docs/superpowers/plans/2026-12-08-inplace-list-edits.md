# In-place list edits + drift reconciliation — implementation plan

Executes the first **Next** item of `ROADMAP.md` ("In-place edits for
`mounts`, `port_forwards`, `additional_disks`") per the approved design
`docs/superpowers/specs/2026-12-08-inplace-list-edits-design.md` (rev. 2,
commit `66a60b1`, operator: "Siga com sua sugestao"). Tasks land green with
their own conventional commit; the ROADMAP bullet moves **Next → Done** in the
final task ("Sempre seguindo e atualizando o roadmap").

The feature is functionally complete after **Task 5** (edit path: Tasks 1–4,
reconciliation: Task 5). Task 6 is acceptance coverage + final gates.

## Context for the implementer

- Repo rules in `AGENTS.md`: provider imports only `internal/domain` (never
  `internal/lima`); all Lima CLI interaction flows through `Controller` →
  `Service`; never write `~/.lima/`; no `//nolint:`; `.golangci.yaml`
  untouched; `make lint` green.
- Lint constraints that bite (seen in the Now batch): cyclop ≤10, funlen ≤60,
  err113 (wrap static sentinels in `fmt.Errorf`), goconst (3+ identical
  strings), wsl_v5, exhaustruct (every struct literal lists ALL fields —
  `domain.ResolvedConfig` literals in tests need the new
  `SetExpressions` field too), varnamelen, paralleltest/tparallel (subtests
  need `t.Parallel()`; `t.Setenv` tests non-parallel).
- Provider tests live in package `provider_test` (external); private symbols
  are exposed through `internal/provider/export_test.go`. Reuse existing
  helpers: `configureRequestFor`, `stateWith`, `tfsdkPlan`, `planValue`,
  `nullState`, `assertDiagDetail`, fakes in `internal/provider/fakes_test.go`
  (`baseInstance()` builds a full `domain.Instance`; `fakeInstanceService`
  records calls — extend it to capture `EditInstance` configs if not already
  done). Shared test constants live in `test_consts_test.go`.
- `internal/lima` tests are package `lima_test` (external) and drive the
  exported API; CLI-level assertions use `helpers.CreateFakeCommand` shell
  doubles that match on positional args (`"disk list --json"` →
  `[ $1 = "disk" ] && ...`). Follow `TestEditInstance`
  (`internal/lima/limactl_instance_test.go`) for arg-capture patterns.
- Acceptance tests live ONLY in `internal/lima` (service level, real Lima
  2.3.0, isolated per-test homes via `accService(t)`,
  `helpers.SkipTestAcc(t)`, `registerInstanceCleanup(t, svc, &name)`,
  `newTestInstanceConfig(...)`, `randomSuffix()`). There is NO
  terraform-plugin-testing in go.mod — do not add it; provider-level
  behaviour is proven with fakes.
- Coverage: 100% for all NEW code (combined baseline is ~99.6% pre-existing).
  Every new branch (error paths, gating, skip cases) needs a unit test.
- Gates per task: `make lint` + targeted `go test ./internal/... -run <Test>`;
  full `make test_unit` before each commit. Task 6 adds `make test_acc`,
  `make docs-check`.
- Commit style: conventional commits, one per task (messages pinned below).

## Verified ground facts (do not re-derive; re-verify only if a step fails)

- `limactl edit --set` takes a repeatable StringArray of yq expressions;
  pure assignments are unaffected by Lima's yq restrictions (`env`/`load`/
  `system` only). The reference provider uses the two-arg form
  `"--set", expr` with `expr = ".mounts = <json>"`
  (`external/reference-provider/internal/lima/commands.go:88-110`).
- Template contributions coexist with declared entries: `limactl create`
  runs `tmpl.Embed(ctx, true, true)` (`cmd/limactl/start.go:340`) →
  `_default/mounts.yaml` adds `mounts: [{location: "~"}]`; base merging does
  NOT re-run on edit. So `--set .mounts = <declared only>` would drop `~`;
  edits must re-append preserved live entries (reference `mergeMounts`,
  `lifecycle.go:643`).
- `inst.Config` (from `limactl list --json` → `domain.Instance.Config`,
  `json.RawMessage`) is Lima's DEFAULTED config (`FillDefault`): `writable`
  nil→false, `mountPoint`→location, mounts merged by mountPoint, location
  cleaned/tilde-expanded, `proto` defaulted, plain mode nils `Mounts`
  (`pkg/limayaml/defaults.go`). Only DECLARED fields may be compared —
  whole-list comparison causes perpetual diffs.
- `plain` is persisted in lima.yaml: `Plain *bool` with json tag `plain`
  (`pkg/limatype/lima_yaml.go:59`) → parseable from `inst.Config`.
- Lima json names for payloads/views:
  - mounts: `location`/`mountPoint`/`writable`/`sshfs`/`9p`/`virtiofs`
    (`pkg/limatype/lima_yaml.go:173+`); nested sshfs `cache`/`followSymlinks`/
    `sftpDriver`; 9p `securityModel`/`protocolVersion`/`msize`/`cache`;
    virtiofs `queueSize`.
  - portForwards: `guestIPMustBeZero`/`guestIP`/`guestPort`/`guestPortRange`/
    `guestSocket`/`hostIP`/`hostPort`/`hostPortRange`/`hostSocket`/`proto`/
    `reverse`/`ignore`/`static` (`lima_yaml.go:310-324`; guestIP/hostIP are
    `net.IP` → marshal/unmarshal as strings).
  - additionalDisks: `name`/`format`/`fsType`/`fsArgs`/`mount`/`mountPoint` —
    IDENTICAL to `domain.AdditionalDisk`'s existing json tags
    (`internal/domain/types.go:238`) → marshal that type directly.
- `domain.MountShape` / `domain.PortForwardShape` are YAML-tagged (port
  forwards have a hand-rolled `MarshalYAML`) and MUST NOT be json-marshalled
  for `--set` payloads — use intermediate JSON shapes (Task 2).
- Create-time list semantics: nil AND `[]` are both filtered by
  `filterZeroValues`/`helpers.IsZero` → `[]` ≡ null ≡ "no declared entries".
  Edit must mirror this.
- The stop → edit → restore flow exists: `applyEdit` → `stopForEdit`
  (lists the instance internally, stops only if Running) → `EditInstance` →
  `restoreRunning` (`resource_instance.go:1006-1215`). `stopForEdit` has
  exactly ONE caller (`applyEdit`) — safe to refactor its signature.
- `Controller.EditInstance` currently: `edit --tty=false` +
  `resolved.OverrideFlags` + name (`limactl_instance.go:85`). `--set` args go
  between OverrideFlags and name.
- Read flow: `Read` → `listHostResource(..., func(live domain.Instance) {
  model.ApplyInstance(live); resp.State.Set(...) })`
  (`resource_instance.go:768-796`). `ApplyInstance` does NOT touch the list
  attributes — reconciliation is additive.

## Task order

1. Domain contract: config-view list fields + `SetExpressions`
2. `--set` expression builder + `Resolve`/`Controller` wiring (internal/lima)
3. Provider list-edit helpers: identity, preservation, no-op guard (pure)
4. Schema switch + Update-path wiring (edit side complete)
5. Read reconciliation (feature complete)
6. Acceptance tests + ROADMAP + final gates

---

## Task 1 — Domain contract: config-view list fields + SetExpressions

Pure data; no behaviour. Everything downstream depends on these names.

### Files

- Edit `internal/domain/types.go`:
  - `InstanceConfigView` (line ~180) gains:
    ```go
    Plain           *bool             `json:"plain,omitempty"`
    Mounts          []MountView       `json:"mounts,omitempty"`
    PortForwards    []PortForwardView `json:"portForwards,omitempty"`
    AdditionalDisks []AdditionalDisk  `json:"additionalDisks,omitempty"`
    ```
    (reuses `AdditionalDisk` — its json tags already match Lima exactly).
  - New view types (parse targets for `inst.Config`; json tags = Lima's):
    ```go
    // MountView is one mount entry as Lima reports it (defaulted config).
    type MountView struct {
        Location   string         `json:"location"`
        MountPoint *string        `json:"mountPoint,omitempty"`
        Writable   *bool          `json:"writable,omitempty"`
        SSHFS      *SSHFSShape    `json:"sshfs,omitempty"`
        NineP      *NinePShape    `json:"9p,omitempty"`
        Virtiofs   *VirtiofsShape `json:"virtiofs,omitempty"`
    }

    // PortForwardView is one port-forward entry as Lima reports it.
    type PortForwardView struct {
        GuestIPMustBeZero *bool  `json:"guestIPMustBeZero,omitempty"`
        GuestIP           string `json:"guestIP,omitempty"`
        GuestPort         *int   `json:"guestPort,omitempty"`
        GuestPortRange    []int  `json:"guestPortRange,omitempty"`
        GuestSocket       string `json:"guestSocket,omitempty"`
        HostIP            string `json:"hostIP,omitempty"`
        HostPort          *int   `json:"hostPort,omitempty"`
        HostPortRange     []int  `json:"hostPortRange,omitempty"`
        HostSocket        string `json:"hostSocket,omitempty"`
        Proto             string `json:"proto,omitempty"`
        Reverse           bool   `json:"reverse,omitempty"`
        Ignore            bool   `json:"ignore,omitempty"`
        Static            bool   `json:"static,omitempty"`
    }
    ```
    `SSHFSShape`/`NinePShape`/`VirtiofsShape` are reused as-is: they carry no
    json tags, and `encoding/json` UNMARSHALS case-insensitively
    (`cache`→Cache, `followSymlinks`→FollowSymlinks, `sftpDriver`→
    SFTPDriver, `securityModel`→SecurityModel, `protocolVersion`→
    ProtocolVersion, `msize`→Msize, `queueSize`→QueueSize). The Task-1 test
    proves this.
  - `ResolvedConfig` (line ~775) gains:
    ```go
    // SetExpressions are `limactl edit --set` yq expressions carrying
    // list values that have no dedicated edit flags (mounts, portForwards,
    // additionalDisks). Empty for create; built by the config router.
    SetExpressions []string
    ```
- New `internal/domain/types_view_test.go` (or extend the existing domain
  test file — check first; package `domain_test` if one exists, else
  `domain`).

### Steps

- [x] **1a. Failing test.** `TestInstanceConfigViewParsesLimaConfig`:
  unmarshal a realistic DEFAULTED Lima config JSON fixture into
  `InstanceConfigView` — include `plain: false` (also a `true` variant),
  mounts (one with `writable: false`, `mountPoint` filled, nested
  `sshfs`/`9p`/`virtiofs` blocks), portForwards (with `proto: "any"`,
  ranges, sockets), additionalDisks. Assert every field lands (esp. the
  case-insensitive nested-shape fields and the `9p` key). Add
  `TestInstanceConfigViewSparse`: `{"images": []}` → all new fields nil
  (omitempty absence → nil pointers/slices).
- [x] **1b. Implement** the types/fields above.
- [x] **1c. Fix exhaustruct fallout**: grep for `ResolvedConfig{` literals
  (tests and `config-router.go`) and add `SetExpressions` (zero value where
  not applicable).
- [x] **1d. Gates**: `make lint`; `go test ./internal/domain/... -run TestInstanceConfigView`;
  `make test_unit`.
- [x] **1e. Commit**: `feat(domain): config view list fields and SetExpressions on ResolvedConfig`

> **Done** — commit `eb83031`. Shipped as designed.

---

## Task 2 — `--set` expression builder + lima wiring

Builds the expressions from typed config; the provider decides WHICH lists to
carry (plain-mode gating and preservation are Task 3/4 — lima stays dumb).

### Files

- New `internal/lima/setexpr.go`:
  - Intermediate JSON shapes (marshal targets for `--set` payloads; exact
    Lima json names, `omitempty` on every optional field so Lima's defaults
    fill what the user did not declare):
    ```go
    type setMount struct {
        Location   string         `json:"location"`
        MountPoint *string        `json:"mountPoint,omitempty"`
        Writable   *bool          `json:"writable,omitempty"`
        SSHFS      *setSSHFS      `json:"sshfs,omitempty"`
        NineP      *setNineP      `json:"9p,omitempty"`
        Virtiofs   *setVirtiofs   `json:"virtiofs,omitempty"`
    }
    type setSSHFS struct {
        Cache          *bool   `json:"cache,omitempty"`
        FollowSymlinks *bool   `json:"followSymlinks,omitempty"`
        SFTPDriver     *string `json:"sftpDriver,omitempty"`
    }
    type setNineP struct {
        SecurityModel   *string `json:"securityModel,omitempty"`
        ProtocolVersion *string `json:"protocolVersion,omitempty"`
        Msize           *string `json:"msize,omitempty"`
        Cache           *string `json:"cache,omitempty"`
    }
    type setVirtiofs struct {
        QueueSize *int `json:"queueSize,omitempty"`
    }
    type setPortForward struct {
        GuestIPMustBeZero *bool  `json:"guestIPMustBeZero,omitempty"`
        GuestIP           string `json:"guestIP,omitempty"`
        GuestPort         *int   `json:"guestPort,omitempty"`
        GuestPortRange    []int  `json:"guestPortRange,omitempty"`
        GuestSocket       string `json:"guestSocket,omitempty"`
        HostIP            string `json:"hostIP,omitempty"`
        HostPort          *int   `json:"hostPort,omitempty"`
        HostPortRange     []int  `json:"hostPortRange,omitempty"`
        HostSocket        string `json:"hostSocket,omitempty"`
        Proto             string `json:"proto,omitempty"`
        Reverse           bool   `json:"reverse,omitempty"`
        Ignore            bool   `json:"ignore,omitempty"`
        Static            bool   `json:"static,omitempty"`
    }
    ```
    Conversion helpers `toSetMount(domain.MountShape) setMount`,
    `toSetPortForward(domain.PortForwardShape) setPortForward` (1:1 field
    copies; pointers shared or re-pointed — either is fine).
  - `func buildSetExpressions(cfg InstanceConfig) []string` — ordered
    `.mounts`, `.portForwards`, `.additionalDisks`; SKIP nil AND empty
    lists (`[]` ≡ null); per list: `json.Marshal` the slice (compact,
    default escaping — valid YAML flow for yq; `domain.AdditionalDisk`
    marshals directly, its json tags are correct) and append
    `fmt.Sprintf(".%s = %s", field, string(json))`. Marshal errors are
    impossible for these shapes but must be handled (err113: wrap with a
    static sentinel, e.g. `fmt.Errorf("encode set expression: %w", err)`).
- Edit `internal/lima/config-router.go` — `Resolve` (line ~93): add
  `SetExpressions: buildSetExpressions(cfg)` to the returned `ResolvedConfig`.
- Edit `internal/lima/limactl_instance.go` — `Controller.EditInstance`
  (line ~85): after `resolved.OverrideFlags`, append
  `"--set", expr` for each `resolved.SetExpressions` (two-arg form, matching
  the reference provider), then name.
- Tests:
  - `internal/lima/config-router_test.go` (or new `setexpr_test.go`, package
    `lima_test`): assert expressions THROUGH the exported `Resolve` (private
    builder is not exported; no export_test.go in internal/lima — follow repo
    convention):
    - `TestResolve_SetExpressions`: cfg with Mounts (incl. nested sshfs/9p/
      virtiofs), PortForwards (ranges, sockets, proto, bools),
      AdditionalDisks → exact `[]string` of 3 expressions in order, exact
      JSON content. Escaping case: mount location with double quote, space
      and unicode (`/tmp/a"b c ç`) → JSON-escaped inside the expression.
    - `TestResolve_SetExpressionsSkipped`: nil lists, empty (`[]`) lists,
      and a bare cfg (scalar-only edit) → `SetExpressions` empty/nil.
  - `internal/lima/limactl_instance_test.go`: extend the `TestEditInstance`
    pattern (fake command capturing args):
    - `TestEditInstance_SetExpressions`: resolved with OverrideFlags + two
      SetExpressions → args are
      `edit --tty=false --cpus=4 --set <expr1> --set <expr2> <name>`
      (assert exact positional order; `--set` and expr are SEPARATE args).
    - `TestEditInstance_NoSetExpressions`: nil SetExpressions → no `--set`
      in args (existing `TestEditInstance` may already cover; extend rather
      than duplicate if it does).
  - Fix exhaustruct in every `ResolvedConfig{...}` literal touched.

### Gates / commit

- [x] `make lint`; targeted tests; `make test_unit`.
- [x] Commit: `feat(lima): build --set expressions for list edits`

> **Done** — commit `0948364`. Shipped as designed.

---

## Task 3 — Provider list-edit helpers (pure functions)

Identity matching, template-entry preservation, and the no-op guard. These
are shared by the edit path (Task 4) and reconciliation (Task 5), so they
live in ONE new file with a single comparison rule set.

### Files

- New `internal/provider/listedit.go` (package `provider`; free functions,
  NOT methods — keeps them exportable for tests):
  - Location normalisation:
    ```go
    // normalizeMountLocation tilde-expands and Cleans a mount location the
    // way Lima does at load. Home-dir errors fall back to the raw input.
    func normalizeMountLocation(loc string) string
    ```
    (`os.UserHomeDir()` + `strings.Replace` leading `~/`… — follow the
    semantics of Lima's expansion; exact impl is the builder's, behaviour is
    pinned by tests: `~/x` → `$HOME/x`, `a//b` → `a/b`, `./a` → `a`.)
  - Identity keys (declared side and view side of each list):
    - mounts: normalized `Location` (Lima's own mount identity — reference
      `mergeMounts` comment, lifecycle.go:651).
    - port forwards: `GuestSocket` if non-empty, else the `GuestPort` value
      (via `strconv.Itoa`), else first element of `GuestPortRange`, else `""`
      (unmatchable → treated as foreign → preserved / never dropped).
      **No proto in the key** — proto changes must REPLACE the entry, not
      duplicate it (deviation from the design doc's "(+proto)", deliberate:
      a proto change keeps the same guest port; including proto would make
      the live old-proto entry look foreign and get preserved alongside the
      new one).
    - additional disks: `Name`.
  - Preservation (live entries that match NO previous declared entry):
    ```go
    func preservedMounts(live []domain.MountView, previous []domain.MountShape) []domain.MountView
    func preservedPortForwards(live []domain.PortForwardView, previous []domain.PortForwardShape) []domain.PortForwardView
    func preservedDisks(live []domain.AdditionalDisk, previous []domain.AdditionalDisk) []domain.AdditionalDisk
    ```
    Order of `live` preserved; declared-side identity computed with the same
    normalisation as the view side.
  - Merge for edit (declared FIRST, then preserved — matches `limactl create`
    order): `mergeMountsForEdit`, `mergePortForwardsForEdit`,
    `mergeDisksForEdit` — each takes declared domain shapes + preserved view
    entries and returns `[]domain.Shape`/`[]domain.AdditionalDisk` (views are
    converted back to declared shapes: view → shape copies identity +
    defaulted fields as-is; Lima re-defaults them on load anyway).
  - Declared-field comparison (THE shared rule set — null/zero-tolerant):
    ```go
    // mountMatchesLive reports whether live already reflects every DECLARED
    // field of declared. Declared-nil pointers / empty strings / false
    // bools / nil slices are NOT declared and never compared (Lima's
    // defaults must not leak into state). Declared mountPoint/writable/
    // nested blocks compare only when declared; a declared value with a nil
    // live counterpart is a mismatch EXCEPT nested option blocks, where a
    // nil live block keeps the declared value (Lima may drop it in plain
    // mode or default it away).
    func mountMatchesLive(live domain.MountView, declared domain.MountShape) bool
    func portForwardMatchesLive(live domain.PortForwardView, declared domain.PortForwardShape) bool
    func diskMatchesLive(live domain.AdditionalDisk, declared domain.AdditionalDisk) bool
    ```
    Port-forward ranges: compare only declared SINGLE ports (guestPort/
    hostPort) — Lima expands ranges, so range equality is unreliable
    (design §4). Declared ranges are skipped in comparison.
  - No-op guard per list:
    ```go
    // listIsNoOp reports whether every entry of `final` already exists in
    // `live` under the same identity with matching declared fields, AND the
    // counts are equal (extra live entries beyond preserved+final would mean
    // --set would drop them — that is a real change, not a no-op).
    func mountsEditIsNoOp(final []domain.MountShape, live []domain.MountView) bool
    func portForwardsEditIsNoOp(final []domain.PortForwardView... ) bool  // builder: mirror mounts
    func disksEditIsNoOp(final []domain.AdditionalDisk, live []domain.AdditionalDisk) bool
    ```
    (Exact signatures: builder mirrors the mounts shape for the other two;
    counts-equal rule is pinned.)
- Edit `internal/provider/export_test.go`: export the helpers under test
  (`PreservedMounts`, `MountsEditIsNoOp`, `MountMatchesLive`,
  `NormalizeMountLocation`, … — one export per function used by tests).
- New `internal/provider/listedit_test.go` (package `provider_test`,
  `t.Parallel()` everywhere): table-driven cases:
  - normalisation: `~/x`, `a//b`, `./a`, plain path, home-dir error path
    (no easy injection — cover the fallback by asserting raw pass-through is
    returned when expansion is a no-op; keep it simple).
  - preservation: template `~` preserved when previous declared lacks it;
    previously-declared entry NOT preserved after being replaced; foreign
    extra entries preserved; order preserved; empty previous → all live
    preserved; empty live → nothing.
  - identity: port forward by socket wins over port; port-only; range-only;
    unmatchable (`""`) → never matches → preserved & never dropped; disks by
    name; mounts by NORMALIZED location (`~/x` declared matches live
    `$HOME/x`).
  - `mountMatchesLive`: declared writable=true vs live false → mismatch;
    declared nil writable vs live false → match (null stays null);
    declared mountPoint nil vs live default → match; declared mountPoint set
    and differing → mismatch; nested sshfs declared vs live differing →
    mismatch; declared nil block vs nil live block → match; declared block
    vs nil live → match (keep declared).
  - `portForwardMatchesLive`: proto/ignore/static/reverse/guestIPMustBeZero
    declared-vs-live; guestIP/hostIP string compare; ranges skipped.
  - `diskMatchesLive`: format/fsType/mount/mountPoint/fsArgs (nil vs set,
    differing).
  - no-op guards: final≡live → true; one field drifted → false; count
    mismatch (live has an extra foreign entry NOT in final) → false; empty
    final vs empty live → true.

### Gates / commit

- [x] `make lint`; targeted tests; `make test_unit`.
- [x] Commit: `feat(provider): list preservation and no-op guard helpers`

> **Done** — commit `a96372b`. Shipped as designed.

---

## Task 4 — Schema switch + Update-path wiring (edit side complete)

### Files

- Edit `internal/provider/resource_instance.go`:
  - Schema (lines ~268–276): `attrAdditionalDisks`, `attrMounts`,
    `attrPortForwards` switch from `nestedListReplaceAttr` to `nestedListAttr`
    (same attribute maps). New descriptions (they ARE the docs —
    `make docs` regenerates; there is no per-resource narrative template):
    - mounts: in-place editable; `null`/`[]` mean no declared mounts; entries
      contributed by Lima's base template (e.g. `~`) are preserved across
      edits; out-of-Terraform changes are reconciled into state on refresh.
    - port_forwards / additional_disks: same wording per list.
  - `instanceEditChanged` (line ~1218): add the three lists via
    ```go
    // listAttrChanged compares two list attributes as declared entries:
    // null and [] are equivalent; unpack errors count as changed (the edit
    // will surface the real error).
    func listAttrChanged(plan, state types.List, unpack func(types.List) (any, error)) bool
    ```
    Hmm — simpler pinned shape: three small wrappers or one generic-free
    helper per list using `MountsFromList`/`PortForwardsFromList`/
    `AdditionalDisksFromList`; compare with `reflect.DeepEqual` after
    normalising nil→empty. Error → true (conservative). Keep cyclop ≤10 by
    delegating to `listsDiffer(a, b any) bool`.
  - `editConfigFromPlan` (line ~1229): gains an `error` return; carries
    `plan.Mounts`/`PortForwards`/`AdditionalDisks` via the FromList helpers
    (null list → nil slice; `[]` → nil too — mirrors create semantics).
    Update the ONLY caller (`applyEdit`) to handle the error with the
    existing "Unable to Edit Instance" diagnostic path.
  - `applyEdit` (line ~1006) — new flow (decompose into free functions to
    keep funlen/cyclop and to stay unit-testable):
    ```go
    func (r *instanceResource) applyEdit(ctx, svc, name, plan, state, resp) {
        inst, err := svc.ListInstance(ctx, name)          // ONE inspect, pre-stop
        // error → "Unable to Edit Instance" diagnostic, return
        editCfg, err := editConfigFromPlan(&plan)        // scalars + declared lists
        // error → diagnostic, return
        editListEntries(inst, &state, editCfg)           // preservation + guards + plain gating (below)
        if !editNeeded(&plan, &state, editCfg) { return } // no-op guard: skip stop/edit/restore entirely
        stopForEdit(ctx, svc, inst)                       // REFACTORED: takes pre-fetched inst, no internal list
        svc.EditInstance(ctx, name, editCfg)              // existing diagnostics
        degraded, err := r.restoreRunning(...)            // unchanged
    }

    // editListEntries rewrites the three list fields of editCfg for in-place
    // edit. Per list (mounts, portForwards, additionalDisks), when the cfg
    // list is non-nil:
    //   1. parse inst.Config into domain.InstanceConfigView; on parse error
    //      → nil the list (silent skip, scalars still edit);
    //   2. preserved := preservedX(view entries, state declared list);
    //   3. final := mergeXForEdit(declared, preserved);
    //   4. if editIsNoOp(final, view entries) → nil the list (no churn);
    //   5. else → set the merged final list on editCfg.
    // Plain gating AFTER step 1: if view.Plain is true → nil the mounts and
    // portForwards lists (Lima nils them in plain mode; emitting would
    // churn); additionalDisks still edit.
    // Lists that did not change (listAttrChanged false) are nil-ed BEFORE
    // this runs (editConfigFromPlan carries plan lists unconditionally —
    // nil them here when plan≡state) so unchanged lists never reach --set.
    func editListEntries(inst domain.Instance, state *InstanceModel, cfg *domain.InstanceConfig)

    // editNeeded: any scalar changed (cpus/memory/disk/vm_type/mount_type —
    // extract the scalar-only comparison from instanceEditChanged, e.g.
    // scalarEditChanged) OR any list field on cfg is non-nil after
    // editListEntries.
    func editNeeded(plan, state *InstanceModel, cfg *domain.InstanceConfig) bool
    ```
    `instanceEditChanged` keeps its current signature/behaviour (scalar OR
    list) — it gates `applyUpdateChanges`; `scalarEditChanged` is the
    scalar-only part reused by `editNeeded`.
  - `stopForEdit` (line ~1180): signature becomes
    `stopForEdit(ctx, svc, inst domain.Instance) error` — drop the internal
    `ListInstance` (single caller, pre-fetched inst passed in).
- Edit `internal/provider/fakes_test.go`: extend `fakeInstanceService` to
  record the `EditInstance` config (e.g. `editCfgs []domain.InstanceConfig`
  or last-edit field) and to serve instances with a chosen `Config`
  (`json.RawMessage`) — `baseInstance()` already exists; add a
  `baseInstanceWithConfig(cfgJSON string)` helper if cleaner.
- Edit `internal/provider/export_test.go`: export `listAttrChanged`,
  `editListEntries`, `editNeeded`, `scalarEditChanged` (and `EditConfigFromPlan`
  if not already exported).
- Tests:
  - Schema: extend the existing resource-schema test (find it in
    `resource_instance_test.go` / `*_schema_test.go`): assert
    `attrMounts`/`attrPortForwards`/`attrAdditionalDisks` have NO
    `RequiresReplace` plan modifier (and that `attrProvision` etc. still do —
    guard against over-switching).
  - `TestListAttrChanged`: null vs `[]` → false (equivalent); null vs
    populated → true; `[]` vs populated → true; differing populations →
    true; equal populations (pointer values equal) → false; malformed list
    (wrong element type — build a bad types.List) → true.
  - `TestEditConfigFromPlanLists`: lists carried; null → nil; `[]` → nil;
    malformed → error.
  - `TestApplyEdit...` (drive through the resource `Update` with fakes,
    following existing Update-test patterns — `configureRequestFor` etc.):
    - mounts change with template `~` in live config → captured edit cfg has
      declared entries FIRST then `~` (order assertion), instance NOT
      replaced (same ID), power state restored.
    - no-op: live config already equals plan declared + template →
      `EditInstance` NEVER called (fake records zero edits), no error, state
      updated.
    - plain live config (`plain: true` in Config JSON) + mounts and
      portForwards change → edit cfg lists nil; additionalDisks change alone
      still edits.
    - unparseable Config JSON → lists dropped silently, scalar change still
      edits (cpus), no error diagnostic.
    - list-only change where final≡live for one list and differs for
      another → only the differing list carried.
    - edit error path → "Unable to Edit Instance" diagnostic (existing
      pattern).
  - `TestEditNeeded` / `TestScalarEditChanged`: scalar-only, list-only,
    both, neither (post-editListEntries nil-ing).
- Run `make docs` (descriptions changed) and verify `make docs-check` passes.

### Gates / commit

- [x] `make lint`; targeted tests; `make test_unit`; `make docs-check`.
- [x] Commit: `feat(provider): in-place edits for mounts, port_forwards and additional_disks`

> **Done** — commit `a456476`. Shipped as designed, plus a merge dedup fix:
> `merge*ForEdit` skips preserved entries colliding with declared entries
> (covered by `TestMergeDropsPreservedCollidingWithDeclared`).

---

## Task 5 — Read reconciliation (feature complete)

Flows out-of-Terraform changes into state so the next plan shows ordinary
diffs. Read MUST NOT fail on reconciliation problems — every failure mode
skips silently.

### Files

- New `internal/provider/instancereconcile.go` (package `provider`):
  ```go
  // reconcileInstanceLists updates the model's mounts / port_forwards /
  // additional_disks state from the live instance config. Declared entries
  // only: entries Lima's templates contributed are ignored. Skips silently
  // when: the state list is null/empty; status is not Running/Stopped;
  // plain is true (mounts/portForwards only); inst.Config fails to parse.
  func reconcileInstanceLists(model *InstanceModel, inst domain.Instance)
  ```
  Per list (mounts shown; others mirror):
  1. state list null/unknown/empty → skip;
  2. status gating: reconcile only when `inst.Status` is Running or Stopped
     (reuse `statusRunning`; add `statusStopped` constant to constants.go if
     not present — goconst-safe);
  3. parse `inst.Config` → `domain.InstanceConfigView` (parse ONCE for all
     three lists — pass the view in; error → skip all);
  4. plain gating for mounts/portForwards (`view.Plain != nil && *view.Plain`);
  5. unpack the state list via the existing FromList helpers; for each
     declared entry: entries whose location contains `{{` are SKIPPED
     (comparison unreliable — design §4); find the live entry by identity
     (Task-3 keys):
     - not found → entry removed externally → DROP from the state list;
     - found → for each DECLARED (non-zero) field where live differs →
       update the state entry's field from the live value (null stays null;
       use the Task-3 comparison rules in reverse);
  6. rebuild the `types.List` from the reconciled slice — add
     `mountsToList`/`portForwardsToList`/`additionalDisksToList` helpers in
     `model.go` mirroring the FromList helpers IF they don't exist (check
     first); unknown elements can't occur post-Get; write back via
     `types.ListValueFrom`/equivalent used by the FromList siblings.
- Edit `internal/provider/resource_instance.go` — `Read` (line ~790): inside
  the `listHostResource` callback, after `model.ApplyInstance(live)`:
  `reconcileInstanceLists(&model, live)`.
- Edit `internal/provider/export_test.go`: export `reconcileInstanceLists`.
- New `internal/provider/instancereconcile_test.go` (package
  `provider_test`, `t.Parallel()`): fixtures = realistic DEFAULTED Lima
  config JSON strings (writable:false filled, mountPoint=location, proto
  "any", template `~` entry). Cases:
  - no drift → state list untouched (byte-equivalent after round-trip);
  - declared writable=true, live false → state updated to false;
  - declared mountPoint set, live differs → updated;
  - declared entry removed externally → dropped from state list;
  - undeclared live entry (`~`) → untouched (never added, never removed);
  - null declared fields stay null despite live defaults;
  - status "Broken"/"Provisioning" → skip;
  - plain live → mounts/portForwards skipped, additionalDisks reconciled;
  - malformed Config JSON → skip, no panic, no error;
  - state list null or `[]` → skip;
  - `{{`-location entry → skipped (neither dropped nor updated);
  - port-forward drift (guestPort/hostPort/proto) → updated; socket identity;
  - disk drift (fsType/mountPoint) → updated; disk by name.
  Drive through the resource `Read` with fakes for at least one end-to-end
  case (drift → state reflects live), plus direct helper-level table tests
  for the rest.
- Check: after reconciliation, a subsequent plan shows the diff — that is
  framework behaviour; assert only that the STATE list differs from the PLAN
  list in the end-to-end test.

### Gates / commit

- [x] `make lint`; targeted tests; `make test_unit` (100% on new code).
- [x] Commit: `feat(provider): reconcile declared list entries against live config`

> **Done** — commit `0cc6fb0`. Deviation: element-wise reconciliation instead
> of rebuilding from the reconciled slice — unchanged entries keep their
> ORIGINAL state object (byte-equivalent when nothing drifted), because
> `FromList` collapses null→zero value and a naive rebuild would turn state
> nulls into `""`/`false`, creating perpetual cosmetic diffs. Port-forward
> rebuilds consult the original state element to keep declared nulls null.

---

## Task 6 — Acceptance tests + ROADMAP + final gates

Service-level acceptance (repo convention — real Lima 2.3.0 VMs; there is no
provider-level TF acceptance harness). Tests live in
`internal/lima/` following `service_acc_test.go` patterns
(`accService(t)`, `helpers.SkipTestAcc(t)`, `t.Parallel()`,
`newTestInstanceConfig(...)`, `registerInstanceCleanup(t, svc, &name)`,
`randomSuffix()`, cleanup ALWAYS even on skip).

### Files

- New `internal/lima/instance_lists_acc_test.go` (package `lima_test`):
  - `TestAccServiceEditListsInPlace`:
    1. create instance with `cfg.Images` (alpine, per existing pattern) and
       declared `cfg.Mounts = [{Location: "/tmp/acc-<suffix>-src"}]` and
       declared `cfg.PortForwards` (guestPort 8080 → hostPort 8080, proto
       "tcp");
    2. `ListInstance` → parse `inst.Config` → assert mounts contain the
       template-contributed `~` entry ALONGSIDE the declared one (proves
       create-time merge);
    3. `EditInstance` with the new declared mounts (location changed) and new
       port forward (guestPort 9090); the edit cfg must carry the MERGED
       lists as the provider would (declared + preserved) — at service level
       the test builds the merged list explicitly (declared new + live `~`
       read in step 2) because preservation is provider-side;
    4. `ListInstance` → assert live mounts == new declared + `~` (as a
       set; order: declared first), port forward == 9090/tcp, instance
       status healthy, SAME instance dir (not replaced — edit never touches
       dir);
    5. **Equivalence guard**: create a SECOND fresh instance with the final
       merged config at create time; assert its live mounts list equals the
       edited instance's (set equality; this is the reference provider's
       `TestAccInstanceMountChangeMatchesFreshCreate` pattern).
  - `TestAccServiceEditAdditionalDisksInPlace`: create with a declared
    `additionalDisks` entry — FIRST verify whether create tolerates an
    additionalDisks entry whose disk does not exist (validation point); if
    create/start rejects it, create the disk first via the disk service
    (`svc.CreateDisk` — check the exported API) or fall back to
    config-level-only assertions via EditInstance on an instance without
    the disk; the acceptance test is the verification — document the
    outcome in the test comment. Edit in place; assert live config reflects
    the change.
  - `TestAccServiceEditListsDriftVisible`: create; then apply a hand edit
    via the exported `Controller` (`lima.NewController` or reuse the
    service's — check construction) running raw
    `edit --tty=false --set '.mounts += [{"location": "/tmp/hand"}]' <name>`
    (two-arg `--set`); `ListInstance` → live config contains the hand entry
    (proves the drift the provider reconciles is real and observable).
    NOTE: provider-side reconciliation (state/plan flow) is unit-tested in
    Task 5 — there is no TF harness here; this test proves the Lima-side
    mechanics only. Say so in the test doc comment.
  - No-op-guard acceptance: NOT needed (unit-proven); skip.
- Edit `ROADMAP.md`: move the item from **Next** to **Done** (top of Done,
  matching the Now-batch wording style).
- Edit `docs/superpowers/plans/2026-12-08-inplace-list-edits.md`: tick all
  checkboxes; add a short "Done" note per task with its commit hash (Now-
  batch plan style).

### Final gates (all must pass before the wrap-up commit)

- [x] `make lint` — 0 issues.
- [x] `make test_unit` — PASS, 100% coverage on all new code
      (`go tool cover -func=.coverage.out` spot-check the new files:
      `setexpr.go`, `listedit.go`, `instancereconcile.go`, the edited
      resource functions). The only uncovered lines are the branches
      documented with `// coverage:` comments (unreachable by construction).
- [x] `make test_acc` — PASS (real Lima 2.3.1 — the plan text's 2.3.0 is
      stale; `make clean_lima` runs first per the Makefile).
- [x] `make docs-check` — up to date (Task 4 description changes).
- [x] Commit: `test: acceptance coverage for in-place list edits; ROADMAP Next→Done`

> **Done** — deviations: (1) a hermetic test home has no
> `_config/default.yaml` layer, so Lima adds no default "~" mount of its own
> and the planned create-time-merge assertion does not hold there; foreign
> entries (what the default layer contributes on real hosts) are simulated
> with an out-of-band `edit --set` in the new
> `TestAccServiceEditPreservesForeignEntries`, whose merged edit list is
> exactly what the provider's Update merge produces. (2) VERIFIED:
> `limactl create` tolerates an `additionalDisks` entry for a disk that does
> not exist yet (Lima 2.3.1); the create-disk-first fallback stays as a
> safety net. (3) The raw-edit drift test builds its Controller through
> `testControllerOptions()` + `TestLimactlBinary` (the empty `Path` the
> helper leaves would fail `exec.LookPath`).

---

## Left to the builder (pinned behaviour, free choice of shape)

- Exact placement of view-conversion helpers (setexpr.go vs model.go).
- Whether `editListEntries` parses the config view once and passes it down
  (preferred) vs per-list parses.
- `listsDiffer` implementation detail (DeepEqual vs JSON round-trip).
- Exact export names in export_test.go (behaviour pinned by the test lists).
- Wording of the three schema Descriptions (must cover: in-place edit,
  null/[] equivalence, template preservation, drift reconciliation).
- Whether `statusStopped` already exists (grep constants.go first).

## Out of scope (explicit)

- Other `RequiresReplace` attributes (provision, env, firmware, containerd,
  probes, images, networks, copy_to_host, …).
- `[]`-means-clear semantics at CREATE time (follow-up candidate; this batch
  only makes edit consistent with today's `[]`≡null).
- Data-source drift reporting.
- Reimplementing Lima's `FillDefault` for normalisation beyond the pinned
  comparison rules.