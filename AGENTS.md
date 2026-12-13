# AGENTS.md

This repo is the **Terraform/OpenTofu provider for Lima** — resources, data sources, and a Go library wrapping the `limactl` CLI for managing Lima VMs, disks, and networks on macOS hosts. `external/reference-provider/` is an example of a competing project (reference only — this repo does not consume it).

## Repo layout

```
main.go               — Composition root: the only place concrete implementations are constructed
internal/provider/    — Terraform provider: resources, data sources, schemas (domain interfaces + pure helpers utilities)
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
make vulncheck       # Scan for known vulnerabilities (govulncheck)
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
make clean_misc      # Removes *.test binaries
make clean_cache     # go clean -testcache
```

Toolchain versions (go, golangci-lint) are pinned in `mise.toml` — the source
of truth; the CI lint job pins golangci-lint to match mise.toml and Go via
`go.mod`. Run tools through mise so local versions match CI.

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
- **Language**: English only for commit messages and user-facing docs; internal audit artifacts under `docs/superpowers/` may use the operator's language.
- **Prohibited**: `Co-Authored-By:` trailers referencing Claude/OpenCode/Copilot/any AI tool; any mention of AI code assistants in the body (e.g., "Generated with Claude Code", 🤖); non-semantic messages (`.`, `initial commit`, `wip`).
- **Merge commits**: exempt from the semantic-release `type(scope)` format. Merges of worktree branches into `dev`, the `dev` → `staging` rc-cycle merges, and the `master` → `staging` re-sync use the `merge:` prefix; the `staging` → `master` promotion merge uses the `release:` prefix. Keep the subject succinct and carry a changelog (Added/Fixed/Changed/Docs) in the body to feed release notes.

## Architecture

- **Provider** (`internal/provider`) depends only on `domain` service interfaces, injected via `provider.Client`, and pure `helpers` utilities (FormatSize/ParseSize/FileExists) — never concrete service implementations; `main.go` wires the concrete `lima.Service` implementations.
- **Controller** wraps `limactl` CLI calls (exec, error handling, binary safety).
- **Service** adds timeouts, keyed locking (per-resource), config resolution, and existence polling.
- **ConfigRouter** resolves templates → YAML overlay → typed field merge → deterministic marshalling → SHA-256 config hash.
- **Poller** uses exponential backoff to wait for resource presence/absence.
- **KeyedLock** serializes concurrent creates/edits per resource. `AwaitSharedSetup` holds the home lock for the whole operation, serializing every mutation that passes through it (no early unlock).
- **CommandError** wraps `limactl` failures with redacted args and sanitized stderr (logrus parsing, progress bar filtering).

## Branch & worktree workflow

- **master and staging are protected**: they never receive direct commits or local merges — they only receive changes via PRs on the remote (when a remote exists, enable branch protection on both there). The main checkout must stay on `dev`.
- **Parallel agents**: several agents may run in this repo at the same time — that is exactly why every activity gets its own worktree. A session must never add commits directly to a root branch (`dev`, `staging`, `master`); commits reach root branches only through the worktree → merge workflow below.
- **Root-branch history is read-only**: never reset, rebase, amend, or force-push over commits that already sit on a root branch — they may belong to the operator or to another parallel agent. If an unexpected commit appears on a root branch, flag it to the operator and wait; do not remove or rewrite it.
- **Two-worktree flow for planned work**: an activity that goes through superpowers planning runs as two consecutive worktree activities, and the main checkout is never used to author files. First a **docs worktree**: open a worktree based on `dev`, write the planning artifacts (design spec, implementation plan) there, commit, merge into `dev`, push `dev`, and remove the worktree. Then an **implementation worktree**: open a second worktree based on the updated `dev`, implement + test, commit, merge into `dev`, push `dev`, and remove the worktree. Planning files are never authored in the main checkout nor copied into the implementation worktree — each phase is its own worktree → merge → remove activity.
- **Every implementation activity** (features, fixes, audit artifacts, dependency updates) runs in a dedicated Orca-managed worktree based on `dev`, created with `orca worktree create --name <task> --no-parent --base-branch dev --json` (each session does this per activity). Orca places the worktree under its own workspaces directory — never inside the repo. Omit `--agent` to use the user's default agent (OpenCode); pass `--agent <id>` and `--prompt "<brief>"` to start the worker with the task in one step (`orca agent installed --json` lists the ids).
- **Worker-driven execution is mandatory**: every implementation activity is executed by Orca worker agents through the orchestration workflow — a fresh implementer worker per task, a fresh task reviewer after each task, and a whole-branch review at the end. This is the SDD loop: the methodology and prompt templates live in the `subagent-driven-development` skill (`~/.agents/skills/`, shared by Orca and OpenCode, alongside `brainstorming`, `writing-plans`, and `requesting-code-review`); Orca workers are the execution mechanism. Native execution (the session implementing tasks itself) is never used — operator ruling, 2026-12-11 (supersedes the 2026-12-10 superpowers subagent ruling).
- **Finish of each activity**: commit inside the worktree → merge the worktree's branch into `dev` from the main checkout → push `dev` to `origin` → remove the Orca worktree (`orca worktree rm --worktree <id> --force --json`). Always push `dev` after the merge: root branches are shared with parallel agents, so an activity is not finished until its commits are on the remote. Cleanup is mandatory after every activity; a stuck worktree is removed the same way with `--force`. Merge mode follows branch size: a **single-commit** activity may fast-forward (`git merge <branch>`); a **multi-commit** activity must merge with `git merge --no-ff <branch>` so the activity stays visible as one `merge:` commit carrying the changelog (see Commit conventions). Individual commits are always preserved — never squash; the merge commit only groups them.
- **Release flow (rc channel)**: worktree → `dev` (unchanged) → PR `dev → staging` (rc cycle) → PR `staging → master` (promotion; cuts the final release) → re-sync PR `master → staging` (mechanical; baseline for the next cycle). Every merge into `staging` publishes `X.Y.Z-rc.N` as a GitHub prerelease; users install prereleases by pinning the exact version (`version = "X.Y.Z-rc.N"` in `required_providers`). Cutting an rc is an operator act: the operator opens the `dev → staging` PR when dev is ready for testing.
- **Promotion and re-sync**: `staging → master` and `master → staging` happen only via PRs on the remote. Never commit or merge to `staging` or `master` locally.

## Gotchas

- `main.go` is the composition root — the only place concrete implementations are constructed. The provider lives in `internal/provider/`.
- `limactl edit` refuses running instances and `limactl stop` refuses stopped ones — the resource orchestrates stop → edit → restore power state during in-place updates.
- `.gitignore` is inverted (whitelist pattern). Only `*.go`, `*.yaml`, `*.sh`, `*.md`, `*.md.tmpl`, `*.tf`, `*.toml`, `Brewfile`, `Makefile`, `.gitignore`, `.gitmodules`, `go.mod`/`go.sum`, `terraform-registry-manifest.json`, and specific dirs (`examples/`, `docs/`, `templates/`, `internal/`, `external/`, `.github/`) are tracked — with explicit exceptions: `CLAUDE.md` is ignored even though `*.md` is whitelisted. `.superpowers/` (SDD workspace) is a tracked placeholder dir — whitelisted at the root, holding a nested `.gitignore` (`*` + `!.gitignore`) that ignores everything inside except the placeholder itself. Orca-managed worktrees live outside the repo (Orca's workspaces directory), so no in-repo worktree dir is tracked.
- `golangci-lint` v2 with 112 linters. All must pass. No `nolint` exceptions.
- Submodules need `git submodule update --init --recursive` after clone.
- Acceptance tests require `limactl` installed and macOS host.
- The main checkout must stay on `dev` — worktree branches are merged into `dev` there; `staging` and `master` are never modified locally.
- Root branches (`dev`, `staging`, `master`) are shared with parallel agents: never commit to them directly and never rewrite their history (reset/rebase/amend/force-push). Flag unexpected commits on a root branch to the operator instead of removing them.
- `helpers.CreateFakeCommand` matches commands by positional args: `"disk list --json"` → shell `[ $1 = "disk" ] && [ $2 = "list" ] && [ $3 = "--json" ]`.
- Plans and specs under `docs/superpowers/` predate the Orca workflow — they reference removed `make automation-*` targets and `superpowers:*` sub-skills. They are records of completed work: use them as format examples, never as command recipes. New plans follow the workflow above.
