# AGENTS.md

This repo is the **lima adapter library** — a Go package wrapping `limactl` CLI for managing Lima VMs, disks, and networks on macOS hosts. The Terraform/OpenTofu provider lives in a separate repo (`external/reference-provider/` git submodule).

## Repo layout

```
internal/lima/      — Core: Controller → Service layer, Lima CLI wrapper
internal/helpers/   — Test doubles, utilities (fake commands, wrappers)
internal/abi/       — Abstractions: YAML, Go version parsing
external/reference-provider/  — Git submodule: Terraform provider (consumes this library)
external/lima-source/       — Git submodule: Lima source (for reference)
```

**Key design rules:**
- All Lima CLI interaction flows through `Controller` → `Service`. Do not call `limactl` elsewhere.
- Never write to `~/.lima/`, import Lima's Go packages, or parse human-oriented CLI tables.
- `//nolint:` directives are strictly prohibited. Do not edit `.golangci.yaml`.

## Commands

```
make test_unit    # Fast: race detector + coverage, fake limactl, no VM
make test         # Full: unit + acceptance (real Lima, spins up VMs)
make test_acc     # Acceptance only
make lint         # gofmt -d + golangci-lint run
make fix          # go mod tidy + gofmt -w + golangci-lint --fix
make build        # Builds terraform-provider-lima binary
make clean_lima   # Tears down all tf-lima-* resources (VMs, disks, networks)
```

## Test conventions

- **Unit tests** (`*_test.go`): Run with `TF_TEST_TARGET=unit make test`. Use `helpers.CreateFakeCommand` to build shell-script test doubles — no real Lima.
- **Acceptance tests** (`*_acc_test.go`): Run with `TF_TEST_TARGET=acc make test`. Spins up real Lima VMs. Skip gracefully with `helpers.SkipTestAcc(t)`.
- **Resource naming**: All resources use prefix `tf-lima-` (e.g., `tf-lima-instance-abc123`).
- **Coverage target**: 100% combined from `make test`. Inspect with `go tool cover -func=.coverage.out`.
- **Always cleanup** resources in `defer` or at end of test, even on skip.

## Architecture

- **Controller** wraps `limactl` CLI calls (exec, error handling, binary safety).
- **Service** adds timeouts, keyed locking (per-resource), config resolution, and existence polling.
- **ConfigRouter** resolves templates → YAML overlay → typed field merge → SHA-256 hash.
- **Poller** uses exponential backoff to wait for resource presence/absence.
- **KeyedLock** serializes concurrent creates/edits per resource. `AwaitSharedSetup` serializes SSH keypair generation at the home level.
- **CommandError** wraps `limactl` failures with redacted args and sanitized stderr (logrus parsing, progress bar filtering).

## Gotchas

- `main.go` is a stub — the real provider code is in `external/reference-provider/`.
- `.gitignore` is inverted (whitelist pattern). Only `*.go`, `*.yaml`, `*.sh`, `*.md`, `*.tf`, `Makefile`, and specific dirs are tracked.
- `golangci-lint` v2 with ~80 linters. All must pass. No `nolint` exceptions.
- Submodules need `git submodule update --init --recursive` after clone.
- Acceptance tests require `limactl` installed and macOS host.
- `helpers.CreateFakeCommand` matches commands by positional args: `"disk list --json"` → shell `[ $1 = "disk" ] && [ $2 = "list" ] && [ $3 = "--json" ]`.
