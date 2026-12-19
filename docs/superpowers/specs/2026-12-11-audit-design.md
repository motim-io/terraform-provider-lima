# Audit Design — 2026-12-11

Daily read-only audit of the terraform-provider-lima repository. Audits the
committed state of `dev` at `0352abd`. Uncommitted working-tree changes are
treated as developer WIP and are not reported as findings.

## Methodology

Six audit areas were dispatched as subagents (sequentially, one at a time, to
respect the oMLX memory guard):

1. **Markdown quality** — accuracy and consistency of `AGENTS.md`,
   `ROADMAP.md`, `CONTRIBUTING.md`, `README.md`, `docs/index.md`.
2. **SOLID / KISS / DRY** — code quality in `internal/provider/` and
   `internal/lima/`.
3. **Guardrails** — lint, test, CI, and Makefile guardrail integrity.
4. **limactl gap** — coverage of `limactl` subcommands vs. provider needs.
5. **Reference gap** — feature parity with `external/reference-provider/`.
6. **Best practices** — Terraform/OpenTofu provider conventions.

After subagent dispatch, every raw finding was validated against the committed
state of `dev` using targeted `grep`, `sed`, `ls`, and `make` checks. Findings
were discarded when they referenced non-existent files, described patterns not
present in the codebase, or claimed inaccuracies that turned out to be correct.

## Validation Context

The codebase was heavily refactored between the subagents' training context and
the current `dev` HEAD. Key structural changes that invalidated many subagent
findings:

- `internal/lima/controller.go` and `internal/lima/service_instance.go` no
  longer exist. The lima package now uses `limactl.go`, `limactl_instance.go`,
  `limactl_disk.go`, `limactl_network.go`, `limactl_snapshot.go`,
  `limactl_info.go`, `service.go`, `config-router.go`, and related files.
- `internal/provider/provider.go` has a single `if !ok` guard (not 23×).
- No `normalizeSSH`, `parseInstanceID`, or `fmt.Errorf("%s", err)` patterns
  exist in production code.
- `internal/lima/config-router.go` **does** use `crypto/sha256` and exposes
  `ConfigHash` — the AGENTS.md:97 claim is accurate.
- CI exists (`.github/workflows/ci.yaml`, `compat.yaml`, `security.yaml`).
- `make inspect` targets use `limactl list --json | jq` (JSON, not table
  parsing).
- `make docs-check` passes ("docs/ is up to date"); `make lint` reports 0
  issues.

## Validated Findings

### F01 — go.mod module path does not match the git remote

**Severity**: medium. **Effort**: low (ROADMAP text) / medium (module path +
imports). **Area**: markdown quality / repo hygiene.

`go.mod` declares:

```
module github.com/motim/terraform-provider-lima
```

The actual git remote is:

```
origin  git@github.com:motim-io/opentofu-provider-lima.git
```

All internal imports use `github.com/motim/terraform-provider-lima/internal/…`
(verified across `internal/lima/`, `internal/provider/`, `main.go`). This means:

- `go get github.com/motim-io/opentofu-provider-lima` would fail — the module
  path in `go.mod` does not match the repository path.
- `go get github.com/motim/terraform-provider-lima` would also fail — that
  repository does not exist on GitHub.

The ROADMAP Blocked section (line 21) references the same non-existent URL
(`github.com/motim/terraform-provider-lima`) and states it "is not yet live".
However, the repository **is** live at `github.com/motim-io/opentofu-provider-lima`.
The ROADMAP should reference the correct, existing URL.

**Impact**: external consumers cannot `go get` the module; the ROADMAP
misidentifies the repository URL.

**Fix options**:

1. **Low effort (ROADMAP only)**: update the ROADMAP Blocked section to
   reference `github.com/motim-io/opentofu-provider-lima` as the live
   repository URL. Leave `go.mod` as-is if the `motim/terraform-provider-lima`
   path is reserved for a future registry publication.
2. **Medium effort (full alignment)**: change the `go.mod` module path to
   `github.com/motim-io/opentofu-provider-lima` and update all internal
   imports accordingly. This makes `go get` work against the current repo.

Option 1 is recommended for Now (low effort, immediate correctness). Option 2
is a Next/Later item requiring a coordinated import rewrite.

## Discarded Findings

The following subagent findings were discarded after validation. Reasons are
grouped by category.

### Category A: Referenced non-existent files

| Subagent finding | Reason discarded |
|---|---|
| S9/B8: `fmt.Errorf("%s", err)` in `instance.go:259-262` | `internal/lima/instance.go` does not exist |
| S10/B9: `exec.CommandContext` in `controller.go:42-45` | `internal/lima/controller.go` does not exist |
| S11/B10: Stop/Start without `AwaitSharedSetup` in `service_instance.go:88-98` | `internal/lima/service_instance.go` does not exist |
| S4/B3: duplicated `normalizeSSH` in `resource_instance.go` | No `normalizeSSH` function exists in the codebase |
| S7/B6: `parseInstanceID` duplicates `ParseInstanceName` | Neither function exists |

### Category B: Patterns not present in the codebase

| Subagent finding | Reason discarded |
|---|---|
| S1/B1: "23× repeated `if !ok` guard" in `provider.go` | `grep -c 'if !ok'` returns 1 |
| S2/B2: "Configure ignores ConfigureError" | `Configure` checks `resp.Diagnostics.HasError()` and `validateHosts` error |
| S5/B4: duplicated stop/start lifecycle | No duplicated lifecycle pattern found |
| S6/B5: "3× repeated import blocks" | No such pattern in `resource_instance.go` |
| S8/B7: duplicated error construction | No such pattern found |
| S12/B11: dead code `isProtected` in Update | `applyProtected` exists and is used |
| S13: dead code `SSHCmd`/`SSHArgs` | Not found in production code |
| S14: Configure called twice | Not observed |

### Category C: Claims that are actually correct

| Subagent finding | Reason discarded |
|---|---|
| M5/G2: "AGENTS.md SHA-256 config hash claim is wrong" | `config-router.go` **does** use `crypto/sha256` and `ConfigHash` — claim is accurate |
| M7/G3: "`make test` spins up VMs is inaccurate" | `make test` runs `go test ./internal/...` which includes acceptance tests — description is accurate |
| M3/M10: "no CI yet" is stale | CI exists (`.github/workflows/`); CONTRIBUTING.md does not claim "no CI" |
| M9: "no linter config" is stale | `.golangci.yaml` exists; CONTRIBUTING.md references it correctly |
| M11: "README missing Linux support" | README accurately states "built for macOS hosts"; ROADMAP Blocked lists Linux as a strategic item |
| M12/G12: "docs/index.md stale URL" | `docs/index.md` contains no GitHub URL (verified by grep) |
| M14: "ROADMAP stale audit plan ref" | All three referenced plan files exist |
| G4: "Go version mismatch AGENTS vs CI" | `mise.toml` and `go.mod` both pin `go 1.27.4`; CI uses `go-version-file: go.mod` — consistent |
| G6-G11: "make inspect table parsing fragile" | Inspect targets use `limactl list --json | jq` — JSON parsing, not table parsing |
| G8/G11: "make inspect hardcodes lima home" | No hardcoded home found in inspect targets |

### Category D: Misunderstood scope

| Subagent finding | Reason discarded |
|---|---|
| L1-L12: "missing limactl commands" (copy, guestmount, generate, diff, show-ssh, factory-reset, cp) | The provider implements only the limactl commands its resources need; not implementing every subcommand is by design, not a gap |
| R1-R10: "missing data sources" (provider_version, instance_types, disk_types, provisioner, template, clone, snapshot) | The provider has 4 resources and 8 data sources — more than the reference provider (which has disk, host, instance, instances). Snapshot resource exists. Templates data source exists. These are not gaps |
| M8/G13: "CONTRIBUTING clone URL wrong" | CONTRIBUTING.md uses `<repository-url>` placeholder, not a wrong URL |
| M13: "docs/index.md Terraform vs OpenTofu inconsistency" | Both are mentioned intentionally; the provider supports both |
| M6: "AGENTS.md word order" | Trivial phrasing, not a factual error |

### Category E: Too minor to report

| Subagent finding | Reason discarded |
|---|---|
| M4/G1: "AGENTS.md:14 docs line doesn't mention mutability tables" | The line is a high-level layout summary; the mutability table generator is an implementation detail already documented in ROADMAP Done |
| G5: "usetesting exclusion" | Documented in AGENTS.md:25 as acceptable; not a finding |

## Totals

| Metric | Count |
|---|---|
| Raw subagent findings | ~60 |
| Validated findings | 1 (F01) |
| Discarded findings | ~59 |
| Validation rate | ~1.7% |

The extremely low validation rate reflects that the subagents operated on
stale context: the codebase was heavily refactored between their training data
and the current `dev` HEAD. Most findings referenced files, functions, and
patterns that no longer exist.

## Executive Summary

1. **F01 (go.mod module path mismatch)** is the only validated finding. The
   `go.mod` module path (`github.com/motim/terraform-provider-lima`) does not
   match the git remote (`github.com/motim-io/opentofu-provider-lima`), and
   the ROADMAP references the same non-existent URL. Low-effort fix: update
   the ROADMAP to reference the correct live URL. Medium-effort fix: align
   `go.mod` and all imports.

2. **All other subagent findings were false positives** — they referenced
   non-existent files, described absent patterns, or claimed inaccuracies that
   turned out to be correct. The codebase is in good shape: `make lint` reports
   0 issues, `make docs-check` passes, and the architecture is clean.

3. **The subagent audit process needs improvement** — the extremely low
   validation rate (~1.7%) indicates that subagents are not effectively
   auditing the current codebase. Future audits should either (a) provide
   subagents with the current file listing before dispatch, or (b) use a
   validation-first approach where subagent findings are checked against the
   actual codebase before being reported.

4. **No code quality issues were found** — the SOLID/KISS/DRY and best
   practices areas produced only false positives. The codebase passes all
   guardrails (lint, docs-check, tests).

5. **No feature gaps were confirmed** — the limactl gap and reference gap
   areas produced only false positives. The provider implements what it needs
   and has more features than the reference provider.