# Design: Examples language compliance

Date: 2026-12-11
Status: approved (operator, 2026-12-11)
Roadmap: Next → Examples language compliance

## Intent

The 2026-12-10 examples/network audit
(`docs/superpowers/plans/2026-12-10-examples-network-audit.md`, finding 1)
found Portuguese comments, output descriptions, and `message` attributes in
all 8 `examples/` files. The project requires English for user-facing docs
(AGENTS.md), and examples ship with the provider on publication. The ROADMAP
item: translate every example and consider a CI language guard.

## Goals

- All 8 `examples/*/main.tf` fully English: header comments, inline
  comments, output `description`s, and `message` attributes.
- A CI language guard: the `examples` job fails if any non-ASCII character
  appears in `examples/**/*.tf`.
- Zero semantic change: same resources, same attributes, same structure —
  text only.

## Non-goals

- Changing example semantics (adding/removing resources or attributes).
- A Portuguese word-list heuristic (fragile; misses unaccented Portuguese,
  false-positives on legitimate English).
- Guarding non-example surfaces: the audit found README, `templates/`, and
  generated `docs/` compliant; `docs/superpowers/` may use the operator's
  language (AGENTS.md).

## Constraints

- `examples/` is user-facing: English only (AGENTS.md).
- The CI `examples` job runs `tofu fmt -check` + `tofu validate` per dir;
  the guard must not disturb those steps.
- `tofu fmt -check` must still pass after translation.
- The guard command must be portable across BSD grep (macOS dev hosts) and
  GNU grep (ubuntu CI runners).

## Approaches considered

- **A — ASCII-only guard in the examples CI job (recommended, operator
  approved):** one grep step failing on any non-ASCII character in
  `examples/**/*.tf`. English infra text is ASCII; the check is robust with
  no false positives on legitimate content. The portable pattern is
  `LC_ALL=C grep -rn '[^ -~]'` (bytes outside printable ASCII; `\x` escapes
  are NOT portable across BSD/GNU grep bracket expressions).
- **B — Portuguese word-list grep:** fragile; misses unaccented Portuguese
  and flags legitimate English words that overlap.
- **C — translation only, no guard:** cheapest, but regressions creep back.

## Design

- Translate every Portuguese line inventoried by the audit (comments, output
  descriptions, `message` attributes in all 8 files), preserving structure,
  resource names, and semantics exactly.
- Add a guard step to the `examples` job in `.github/workflows/ci.yaml`:
  `LC_ALL=C grep -rn '[^ -~]' examples/ --include='*.tf'` — fail with a
  clear message pointing at the English-only rule.
- The guard is an inline CI step (a single grep — no new script or make
  target); the same command is runnable locally.

## Left to the builder

- Exact translation wording (English, natural, consistent with the tone of
  the generated docs).
- Guard step name and failure-message wording.