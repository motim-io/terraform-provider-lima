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
external/reference-provider/  — Git submodule: example of a competing project (reference only)
external/lima-source/         — Git submodule: Lima source (for reference)
```

**Key design rules:**
- All Lima CLI interaction flows through `Controller` → `Service`. Do not call `limactl` elsewhere.
- Never write to `~/.lima/`, import Lima's Go packages, or parse human-oriented CLI tables.
- `//nolint:` directives are strictly prohibited. Do not edit `.golangci.yaml`.

## Commands

```
make test_unit    # Fast: race detector + coverage, fakes only, no VM
make test         # Full: unit + acceptance (real Lima, spins up VMs)
make test_acc     # Acceptance only
make lint         # gofmt -l (fails on unformatted) + golangci-lint run
make fix          # go mod tidy + gofmt -w + golangci-lint --fix
make build        # Builds terraform-provider-lima binary
make docs         # Regenerates docs/ from templates/ + schema (tfplugindocs)
make docs-check   # Fails if docs/ is stale vs templates/ + schema
make clean_lima   # Tears down all tf-lima-* resources (VMs, disks, networks)
```

## Test conventions

- **Unit tests** (`*_test.go`): Run with `make test_unit`. Provider tests use fake `domain` services; `internal/lima` tests use `helpers.CreateFakeCommand` shell-script doubles — no real Lima.
- **Acceptance tests** (`*_acc_test.go`): Run with `make test_acc`. Spin up real Lima VMs in isolated per-test homes. Skip gracefully with `helpers.SkipTestAcc(t)`.
- **Resource naming**: All resources use prefix `tf-lima-` (e.g., `tf-lima-instance-abc123`).
- **Coverage target**: 100% combined from `make test`. Inspect with `go tool cover -func=.coverage.out`.
- **Always cleanup** resources in `defer` or at end of test, even on skip.

## Architecture

- **Provider** (`internal/provider`) depends only on `domain` service interfaces, injected via `provider.Client`; `main.go` wires the concrete `lima.Service` implementations.
- **Controller** wraps `limactl` CLI calls (exec, error handling, binary safety).
- **Service** adds timeouts, keyed locking (per-resource), config resolution, and existence polling.
- **ConfigRouter** resolves templates → YAML overlay → typed field merge → SHA-256 hash.
- **Poller** uses exponential backoff to wait for resource presence/absence.
- **KeyedLock** serializes concurrent creates/edits per resource. `AwaitSharedSetup` serializes SSH keypair generation at the home level.
- **CommandError** wraps `limactl` failures with redacted args and sanitized stderr (logrus parsing, progress bar filtering).

## Gotchas

- `main.go` is the composition root — the only place concrete implementations are constructed. The provider lives in `internal/provider/`.
- `limactl edit` refuses running instances and `limactl stop` refuses stopped ones — the resource orchestrates stop → edit → restore power state during in-place updates.
- `.gitignore` is inverted (whitelist pattern). Only `*.go`, `*.yaml`, `*.sh`, `*.md`, `*.md.tmpl`, `*.tf`, `*.toml`, `Brewfile`, `Makefile`, `go.mod`/`go.sum`, `terraform-registry-manifest.json`, and specific dirs (`examples/`, `docs/`, `templates/`, `internal/`, `external/`, `cmd/`, `.github/`) are tracked.
- `golangci-lint` v2 with ~80 linters. All must pass. No `nolint` exceptions.
- Submodules need `git submodule update --init --recursive` after clone.
- Acceptance tests require `limactl` installed and macOS host.
- `helpers.CreateFakeCommand` matches commands by positional args: `"disk list --json"` → shell `[ $1 = "disk" ] && [ $2 = "list" ] && [ $3 = "--json" ]`.
