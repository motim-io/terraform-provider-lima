# Contributing

Thanks for your interest. This is an open-source project under the MIT license.

By taking part you agree to the [Code of Conduct](CODE_OF_CONDUCT.md).

Using the provider needs none of this — see the [README](README.md) for that.

**Getting involved**

- [Getting help, versus reporting a bug](#getting-help-versus-reporting-a-bug)
- [Scope of pull requests](#scope-of-pull-requests)
- [Commits](#commits)
- [Licence](#licence)

**Working on the code**

- [Getting set up](#getting-set-up)
- [Make targets](#make-targets)
- [Before opening a pull request](#before-opening-a-pull-request)
- [Architecture guidelines](#architecture-guidelines)
- [Running your own build against a real configuration](#running-your-own-build-against-a-real-configuration)

## Getting help, versus reporting a bug

These are different things and they go to different places.

| You have | Use |
| -------- | --- |
| A question, or a configuration that does not work the way you expected | Discussions or issues |
| A reproducible defect in the provider | Bug report |
| A capability the provider does not have | Feature request — check [`ROADMAP.md`](ROADMAP.md) first |
| A suspected vulnerability | [`SECURITY.md`](SECURITY.md) — **not** a public issue |
| A problem that also happens when you run `limactl` directly | [lima-vm/lima](https://github.com/lima-vm/lima/issues) — this provider is a wrapper |

Before filing a bug, please confirm it is the provider and not Lima: run the
equivalent `limactl` command by hand. That single step resolves most reports,
and the answer belongs in the issue either way.

## Scope of pull requests

Please **open an issue before writing a significant feature.** A merged feature
transfers its maintenance to the maintainers indefinitely. This provider has a
deliberately narrow contract with `limactl` — several capabilities that look
like obvious additions are absent on purpose, with the reasoning recorded in
[`ROADMAP.md`](ROADMAP.md).

Always welcome without prior discussion:

- Bug fixes
- Documentation corrections
- Updates to existing features that don't change behavior

## Commits

This project uses **strict [Conventional Commits](https://www.conventionalcommits.org/)**:
`type(scope): description`.

- **Type** (required, one of): `feat`, `fix`, `docs`, `style`, `refactor`, `perf`,
  `test`, `build`, `ci`, `chore`, `revert`. Add `!` after the scope for a breaking change.
- **Scope** (required): the area you changed, lowercase kebab-case — e.g. `lima`,
  `provider`, `domain`, `helpers`, `abi`, `make`, `docs`, `examples`.
- **Subject**: imperative mood, lowercase first letter, no trailing period, ≤ 72
  characters, specific about what changed.
- **Body** (optional): explain **what** and **why**, not just **how**. Reference
  issue numbers when applicable.
- **Language**: English only.
- **No AI-assistant references**: no `Co-Authored-By:` trailers or body mentions of
  Claude, OpenCode, Copilot, or any code-assistance tool.

```console
feat(provider): add running attribute to lima_instance
fix(lima): stop before edit, restore power state after
docs(readme): sync schema and make targets
```

## Licence

This project is licensed under the [MIT License](LICENSE.md).

## Getting set up

```console
$ git clone <repository-url>
$ cd terraform-provider-lima
$ make build
$ make test_unit
```

Unit tests need no Lima installation and create no VMs.

What you need:

- Go 1.27.4+
- [Lima](https://lima-vm.io/docs/installation/) 2.3.0+ (tested up to 2.3.1) with `limactl` on `PATH` — only for acceptance tests

## Make targets

```console
$ make build         # build the binary to bin/terraform-provider-lima
$ make lint          # gofmt + golangci-lint (checks only, no auto-fix)
$ make fix           # go mod tidy + gofmt -w + golangci-lint --fix
$ make update        # update dev tooling (brew, mise, Go modules)
$ make version-sync  # sync pinned versions (Go, Lima, submodules)
$ make test_unit     # unit tests (race detector + coverage), no VM required
$ make test_acc      # acceptance tests only, spins up real VMs
$ make test          # full suite: unit + acceptance
$ make coverage_view # open coverage report in browser
$ make inspect       # list tf-lima-* VMs, disks, and networks
$ make install       # build and copy to OpenTofu plugin directory
$ make uninstall     # clean + remove the installed provider binary
$ make clean_lima    # delete all tf-lima-* VMs/disks/networks
$ make clean         # full clean (bin + Lima resources + coverage + cache + misc)
```

## Before opening a pull request

```console
$ make lint
$ make test_unit
```

That runs formatting check, linting, and unit tests — the same gates that
should be enforced by CI.

If you touched anything that talks to `limactl`, also run the acceptance tests:

```console
$ make test_acc
```

They create real VMs in isolated per-test Lima homes and never touch your
`~/.lima`.

## Architecture guidelines

The provider follows a layered architecture:

```
composition root — wires concrete implementations   main.go
                    ↓
Terraform provider / resource / data source     internal/provider
                    ↓  (depends only on domain interfaces)
domain interfaces + types                       internal/domain
                    ↓
limactl CLI adapter + service + flag builders   internal/lima
                    ↓
pure utilities + abstractions          internal/helpers, internal/abi
```

- The Terraform layer **never** constructs command lines — resources depend only on `domain` service interfaces; `lima.Service` implements them.
- The CLI adapter owns binary discovery, argument construction, execution, and output parsing.
- Helpers are pure utilities and test doubles; `abi` holds YAML and Go-version abstractions.

`limactl` is treated as the public integration API. The provider **never**:

- writes to `~/.lima/<instance>/lima.yaml` or any file under `LIMA_HOME`
- removes Lima directories directly
- builds disks or drives QEMU, Virtualization.framework or SSH itself
- imports Lima's internal Go packages
- parses human-oriented tables when machine-readable output exists
- invokes a shell — arguments go to `exec.CommandContext` as separate tokens

**Nolint directives are strictly prohibited.** Never use `//nolint:` comments.
Refactor code to pass all lint checks. If a linter produces a false positive,
ask the maintainers before making any changes.

**Do not edit `.golangci.yaml`.** If stuck on a lint rule, consult the
maintainers rather than modifying the linter configuration.

## Running your own build against a real configuration

Build the provider and install it in your OpenTofu plugin directory:

```console
$ make install
```

Then run `terraform plan` / `terraform apply` as usual with the built binary.
Changes take effect immediately after a rebuild.
