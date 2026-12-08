# Design: Template discovery and pinning (stages 1–2)

Date: 2026-12-08
Status: approved (data source shape + validation severities, operator answers to the two scope questions); revised after builder check (Sound with fixes — all findings incorporated below)
Roadmap: Next → first item ("Template discovery and pinning")

## Intent

Templates are the primary way to declare a Lima instance, but discovering
what exists is awkward: `lima_host` exposes the raw catalogue (name +
location), nothing tells the user which templates are **moving targets**
(`template:ubuntu` silently upgrades its underlying image over time —
reproducing a plan months later can create a different OS version), and a
typo in `template` is only caught at apply time, after the plan looked clean.

This feature adds:

1. A rich **`lima_templates`** data source — the catalogue plus a
   moving-target classification, with filters, working on remote hosts too.
2. **Plan-time template validation** on the instance resource — the chosen
   template must exist (error), and moving targets get a warning that
   suggests pinned siblings.

## Goals

- `lima_templates` data source: `host` (optional, like every other data
  source), `name_prefix` filter, `include_internal` toggle (default false —
  hides `_default/*`, `_images/*`); output list of
  `{name, location, moving_target}`. Built on `HostService.Info`
  (`limactl info`) — works on remote hosts, no extra Lima calls.
- Moving-target classification: a bare name `X` is a moving target when the
  catalogue contains versioned siblings `X-<digits/dots>` (e.g. `ubuntu` +
  `ubuntu-24.04`). One shared helper feeds both the data source column and
  the plan-time warning.
- Plan-time validation (instance `ModifyPlan`, new — the resource has none
  today):
  - `template:X` missing from the catalogue → **error** (fail fast before
    any apply; operator-approved severity).
  - `template:X` that is a moving target → **warning** listing the versioned
    siblings ("consider `ubuntu-24.04`" instead).
  - Local template path (no `template:` prefix) that does not exist →
    **error**.
  - Best-effort like the snapshot `ModifyPlan` precedent: silently skip on
    destroy plans, unchanged templates, nil client, unknown host values, and
    unreachable limactl.
- 100% unit coverage on new code; docs regen via `make docs` (new data
  source schema).

## Non-goals

- Curated marketplace / template registry (ROADMAP: Later).
- Resolving templates in the data source (images, versions) — ~130
  `limactl template copy` calls per read; rejected as overkill.
- The broader plan-time validators item (name shape, size parsing, YAML
  parsing, port ranges) — separate ROADMAP item; this feature validates
  only the `template` attribute.
- Cross-attribute validation (the template-vs-images/clone conflicts are
  already enforced at apply in `validateInstanceConfig`; the broader
  duplicate-mount/port-forward suite) — separate ROADMAP item.
- Auto-pinning (rewriting `template:ubuntu` to a pinned sibling) — the
  provider never mutates the user's config; the warning only suggests.

## Constraints

- Provider imports only `internal/domain`; **no domain changes** —
  `HostInfo.Templates []TemplateInfo` already exists and `HostService.Info`
  is already in the interface.
- Catalogue is the source of truth, verified against Lima 2.3.1 source:
  `limactl info` templates come from `templatestore.Templates()`, which
  searches the SAME directories (LIMA_HOME templates + share dirs) as
  resolution (`templatestore.Read`). User-added templates appear in the
  catalogue, so catalogue membership ≈ resolvability.
- References containing `://` (URLs) skip the existence check — they are
  not catalogue entries and cannot be verified offline (Lima 2.3.1 does not
  resolve `template:https://...` via `template copy --fill` anyway; apply
  surfaces any failure).
- No `//nolint:`; `make lint` green; backward compatible (new data source +
  new diagnostics only).

## Approaches considered

1. **Data source shape.** (a) name + location + `moving_target` + filters —
   chosen (operator-approved). (b) also resolve every template — rejected
   (cost). (c) name + location only — rejected (no value over `lima_host`).
2. **Validation severities.** (a) error for missing template, warning for
   moving targets, best-effort skips — chosen (operator-approved). (b) all
   warnings — rejected (loses fail-fast). (c) moving-target warning only —
   rejected (existence already fails at apply; plan-time check is the point).
3. **Classification heuristic.** Versioned-sibling rule over the catalogue
   (chosen — zero cost, verified on the real catalogue: flags ubuntu,
   debian, alpine, almalinux, rocky, fedora, centos-stream, opensuse-leap,
   oraclelinux, freebsd, macos, windows). Alternatives rejected: resolving
   every candidate (cost), curated hardcoded list (fragile across Lima
   versions). Known limitation: the heuristic misses drift classes whose
   moving target has no versioned sibling — `archlinux` (rolling),
   `ubuntu-lts` and `opensuse` (their YAML drifts via `_images/*`
   references Lima bumps over time). Defensible: there are no pinned
   siblings to suggest for them; the data source column and the warning
   are best-effort, not a guarantee.

## Design

### `lima_templates` data source

New `data_source_templates.go`, following the disks/instances data source
pattern:

- Schema attributes: `host` (optional), `name_prefix` (optional),
  `include_internal` (optional bool), `templates` (computed list),
  `total_count` (computed). Reuse existing constants where they exist
  (`attrHost`, `attrTemplates`, `attrName`, `attrLocation`,
  `attrTotalCount`); new constants only for `name_prefix`,
  `include_internal`, `moving_target`.
- **Config model mirrors the full schema 1:1** — the framework's
  `Config.Get` hard-fails on struct fields/attributes mismatch, so
  `templatesConfigModel` carries the computed fields too (exactly as
  `disksConfigModel`/`instancesConfigModel` do).
- **`include_internal` has no schema default** — data-source bool
  attributes have no `Default` field (unlike resource attributes).
  Implement null→false inside `Read` and state the default in the
  attribute `Description` (what tfplugindocs renders). First optional
  bool in a data source — no in-repo precedent to copy.
- Output: `templates` list of `{Name, Location, MovingTarget}` +
  `total_count` + host echoed into state (disks/instances pattern).
- Read: `dataSourceClient` → `ForHost(host)` → `Host.Info(ctx)` → filter
  (internal = name starts with `_`, hidden unless `include_internal`;
  `name_prefix` prefix match) → classify → set state.
- Registered in `provider.go` `DataSources()`.

### Moving-target classification (shared helper)

New `templates.go` in `internal/provider` (helper file; provider-local —
presentation/validation logic, single package pair of consumers):

- `movingTargetNames(catalogue []domain.TemplateInfo) map[string]bool` —
  bare names that have a public (non-`_`) versioned sibling
  (`^(.+)-[\d.]+$` over catalogue names; siblings must be public).
- Catalogue names may contain `/` (`_images/ubuntu-24.04`,
  `experimental/almalinux-kitten-10` — `templatestore` walks
  directories recursively). The greedy `(.+)` matches across `/`, which
  is the desired behavior: `experimental/*` templates count as public
  (only `_`-prefixed names are internal), so
  `experimental/almalinux-kitten` is flagged against its
  `experimental/almalinux-kitten-10` sibling.
- Used by the data source (per-row `moving_target`) and by `ModifyPlan`
  (warning + sibling suggestions — list ALL versioned siblings in
  catalogue/alphabetical order; no "latest" picking, which would need
  version comparison and can misorder dotted versions).

### Plan-time validation (instance `ModifyPlan`)

New `ModifyPlan` on `instanceResource` (snapshot precedent: set
`resp.Plan = req.Plan` first; the framework runs ModifyPlan after plan
modifiers and regardless of RequiresReplace, so template changes do
reach it):

- Skip when: plan is null (destroy), `template` unchanged between plan and
  state (validate on create and on template change only — avoids
  re-warning on unrelated diffs), template null/unknown, client nil, the
  host's `HostService` is nil (test clients may wire none), or
  `Host.Info` fails (best-effort).
- **Host resolution: `ForHost` + silent skip, NOT `resolveHostServices`**
  (the snapshot precedent; `resolveHostServices` adds an "Invalid Host"
  error diagnostic, which would turn the best-effort check into a hard
  plan error). Also **skip when the `host` attribute is unknown** —
  `hostFromModel` coerces unknown/null to `"local"`, and validating an
  unknown-host instance against the LOCAL catalogue would produce false
  plan-blocking errors for templates that exist on the remote.
- `template:X` (strip the `template:` prefix) — existence check, with
  normalization mirroring `templatestore.Read`:
  - skip when X contains `://` (not a catalogue entry; Lima 2.3.1 does
    not resolve `template:https://...` via `template copy --fill` either,
    but skipping keeps the check future-proof — apply surfaces failures),
  - skip when `filepath.Ext(X)` is a non-digit extension of length ≥ 2
    (e.g. `foo.sh` — resolves as-is from the template dirs and is never
    catalogue-listed, which only lists `.yaml` files),
  - otherwise check catalogue membership of X AND of X with a `.yaml`
    suffix stripped (`template:ubuntu.yaml` resolves at apply but the
    catalogue lists `ubuntu`); missing from both → **error**
    ("Template Not Found" + remedy: check `lima_templates`).
  - X flagged as a moving target → **warning** listing the versioned
    siblings.
- Otherwise (local path): existence check mirroring `templateExists`
  (regular file OR directory — not `IsRegular()` only). Missing →
  **error** ("Template File Not Found"). The apply path reads the same
  relative path from the module root, so plan-time CWD matches.

### Docs / examples

- `make docs` regenerates the new data source page (tfplugindocs, schema
  driven — no new template files needed; `templates/` holds only
  `index.md.tmpl`). `make docs-check` does not consume `examples/`.
- `examples/data-sources/main.tf`: add a `lima_templates` example (list
  templates, filter by prefix). CI (`.github/workflows/ci.yaml`) runs
  `tofu fmt -check` and `tofu validate` over every `examples/*/` — the
  example must be fmt-clean and schema-valid; house style is Portuguese
  comments.

## Left to the builder

- Exact diagnostic summaries/details (must name: the template reference,
  the remedy — `lima_templates` for discovery, pinned siblings for the
  warning).
- Whether the classification helper lives in `templates.go` or beside the
  data source (either is fine; one shared definition). Note the
  `testpackage` linter forces `package provider_test` — the unexported
  helper needs an `export_test.go` wrapper (established pattern).
- Test structure/names. The list below is a FLOOR for the stated 100%
  unit coverage, not a ceiling:
  - classification table: bare with siblings, bare without, internal
    (`_`) names never flagged and never sibling sources, `/`-names
    (`experimental/*`), versioned names never flagged themselves,
    digit-extensions (`ubuntu-24.04`) vs `.yaml`-suffix refs.
  - data source: all templates, `name_prefix` filter, `include_internal`
    (null→false and true), remote host, `Info` error, no-service error.
  - ModifyPlan: missing template → error; moving target → warning with
    siblings; local path missing → error; local path exists → no
    diagnostic; `://` ref skip; non-digit-extension ref skip; `.yaml`
    suffix normalization; null template (images-only) skip; unknown
    template skip; nil-client skip; unknown-host skip (must NOT validate
    against local); create with valid template → no diagnostic;
    unchanged template → skip; `Info` failure → skip; removed/unknown
    host → silent skip (no "Invalid Host" error).