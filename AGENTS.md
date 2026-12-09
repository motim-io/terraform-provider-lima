# AGENTS.md

This repo is the **Terraform/OpenTofu provider for Lima** — resources, data sources, and a Go library wrapping the `limactl` CLI for managing Lima VMs, disks, and networks on macOS hosts. `external/reference-provider/` is an example of a competing project (reference only — this repo does not consume it).

## Repo layout

```
main.go               — Composition root: the only place concrete implementations are constructed
internal/provider/    — Terraform provider: resources, data sources, schemas (domain interfaces only)
internal/domain/      — Interfaces + types: the contract between provider and lima
internal/lima/        — Core: Controller → Service layer, Lima CLI wrapper
internal/helpers/     — Test doubles, utilities (fake commands, wrappers)
internal/abi/         — Abstractions: YAML, Go version parsing
docs/                 — Generated docs (tfplugindocs from templates/ + schema); includes superpowers/ (plans, specs)
examples/             — Configuration examples, validated in CI
templates/            — Docs templates — source of the generated docs/
external/reference-provider/  — Git submodule: example of a competing project (reference only)
external/lima-source/         — Git submodule: Lima source (for reference)
```

**Key design rules:**
- All Lima CLI interaction flows through `Controller` → `Service`. Do not call `limactl` elsewhere.
- Never write to `~/.lima/`, import Lima's Go packages, or parse human-oriented CLI tables.
- `//nolint:` directives are strictly prohibited. Do not edit `.golangci.yaml`.
- The existing scoped exclusion of `usetesting` for acceptance-test files in `.golangci.yaml` (justified in-file) is acceptable as-is — it aligns the guardrail with reality. No new exceptions are authorized.

## Commands

```
make test_unit        # Fast: race detector + coverage, fakes only, no VM
make test            # Full: unit + acceptance (real Lima, spins up VMs)
make test_acc        # Acceptance only
make coverage_view   # Opens .coverage.out in a browser (go tool cover -html)
make lint            # gofmt -l (fails on unformatted) + golangci-lint run
make fix             # go mod tidy + gofmt -w + golangci-lint --fix
make build           # Builds terraform-provider-lima binary
make install         # Builds and copies the binary into the local OpenTofu plugin dir
make uninstall       # Removes the installed binary (runs make clean first)
make docs            # Regenerates docs/ from templates/ + schema (tfplugindocs)
make docs-check      # Fails if docs/ is stale vs templates/ + schema
make update          # Updates everything: brew packages + mise tools + Go deps
make update-brew     # brew bundle install
make update-mise     # mise trust + mise upgrade
make update-go       # go get -u ./...
make version-sync    # Syncs Go version, maxTestedLimactlVersion, and submodule tags
make version-sync-go # Pins go.mod + mise.toml to the current Go version
make version-sync-lima # Sets maxTestedLimactlVersion to the installed limactl version
make version-sync-submodules # Checks out submodules at the matching version tags
make inspect         # Lists all tf-lima-* resources (instances, disks, networks)
make inspect_instance # Lists tf-lima-* instances
make inspect_disk    # Lists tf-lima-* disks
make inspect_network # Lists tf-lima-* networks
make clean           # Full clean: bin + Lima resources + coverage + cache + misc
make clean_bin       # Removes bin/
make clean_lima      # Tears down all tf-lima-* resources (VMs, disks, networks)
make clean_coverage  # Removes coverage files (*.out, coverage_*)
make clean_misc      # Removes *.test binaries and .superpowers/
make clean_cache     # go clean -testcache
make automation-worktree-add    # Adds the automation worktree at HEAD
make automation-worktree-clean  # Force-removes the automation worktree (ignores missing)
make automation-commit          # Commits changes inside the automation worktree
make automation-merge           # Merges the automation worktree HEAD into the current branch
make automation-sync-main       # git submodule update --init --recursive
make automation-worktree-remove # Removes the automation worktree
```

## Test conventions

- **Unit tests** (`*_test.go`): Run with `make test_unit`. Provider tests use fake `domain` services; `internal/lima` tests use `helpers.CreateFakeCommand` shell-script doubles — no real Lima.
- **Acceptance tests** (`*_acc_test.go`): Run with `make test_acc`. Spin up real Lima VMs in isolated per-test homes. Skip gracefully with `helpers.SkipTestAcc(t)`.
- **Resource naming**: All resources use prefix `tf-lima-` (e.g., `tf-lima-instance-abc123`).
- **Coverage target**: 100% combined from `make test`. Inspect with `go tool cover -func=.coverage.out`.
- **Always cleanup** resources in `defer` or at end of test, even on skip.

## Commit conventions

Every commit message uses **strict Conventional Commits**: `type(scope): description`.

- **Type** (required, one of): `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`. Append `!` after the scope for a breaking change (e.g., `feat(lima)!:`).
- **Scope** (required): the area changed, lowercase kebab-case, no spaces. Established vocabulary: `lima`, `provider`, `domain`, `helpers`, `abi`, `repo`, `make`, `docs`, `examples`, `ci`. Derive new scopes from the package or area touched.
- **Subject**: imperative mood ("add", not "added"), lowercase first letter, no trailing period, ≤ 72 characters, specific about what changed.
- **Body** (optional): after a blank line, explain **why**, not how. Reference issue numbers when applicable.
- **Language**: English only — no Portuguese or any other language in code, docs, or messages.
- **Prohibited**: `Co-Authored-By:` trailers referencing Claude/OpenCode/Copilot/any AI tool; any mention of AI code assistants in the body (e.g., "Generated with Claude Code", 🤖); non-semantic messages (`.`, `initial commit`, `wip`).

## Architecture

- **Provider** (`internal/provider`) depends only on `domain` service interfaces, injected via `provider.Client`; `main.go` wires the concrete `lima.Service` implementations.
- **Controller** wraps `limactl` CLI calls (exec, error handling, binary safety).
- **Service** adds timeouts, keyed locking (per-resource), config resolution, and existence polling.
- **ConfigRouter** resolves templates → YAML overlay → typed field merge → SHA-256 hash.
- **Poller** uses exponential backoff to wait for resource presence/absence.
- **KeyedLock** serializes concurrent creates/edits per resource. `AwaitSharedSetup` holds the home lock for the whole operation, serializing every mutation that passes through it (no early unlock).
- **CommandError** wraps `limactl` failures with redacted args and sanitized stderr (logrus parsing, progress bar filtering).

## Gotchas

- `main.go` is the composition root — the only place concrete implementations are constructed. The provider lives in `internal/provider/`.
- `limactl edit` refuses running instances and `limactl stop` refuses stopped ones — the resource orchestrates stop → edit → restore power state during in-place updates.
- `.gitignore` is inverted (whitelist pattern). Only `*.go`, `*.yaml`, `*.sh`, `*.md`, `*.md.tmpl`, `*.tf`, `*.toml`, `Brewfile`, `Makefile`, `.gitignore`, `.gitmodules`, `go.mod`/`go.sum`, `terraform-registry-manifest.json`, and specific dirs (`examples/`, `docs/`, `templates/`, `internal/`, `external/`, `cmd/`, `.github/`) are tracked.
- `golangci-lint` v2 with 112 linters. All must pass. No `nolint` exceptions.
- Submodules need `git submodule update --init --recursive` after clone.
- Acceptance tests require `limactl` installed and macOS host.
- `helpers.CreateFakeCommand` matches commands by positional args: `"disk list --json"` → shell `[ $1 = "disk" ] && [ $2 = "list" ] && [ $3 = "--json" ]`.
