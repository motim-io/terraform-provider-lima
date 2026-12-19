# terraform-provider-lima

[!License: MIT](https://img.shields.io/badge/License-MIT-green.svg)  [![Quality gate status](https://sonarcloud.io/api/project_badges/measure?project=motim-io_terraform-provider-lima&metric=alert_status)](https://sonarcloud.io/summary/new_code?id=motim-io_terraform-provider-lima)

An [OpenTofu](https://opentofu.org) / [Terraform](https://www.terraform.io) provider for managing [Lima](https://lima-vm.io) virtual machines, disks, networks, and snapshots on macOS, Linux, and Windows hosts.

Lima runs lightweight Linux virtual machines on macOS, Linux, and Windows — using [Virtualization.framework](https://developer.apple.com/documentation/virtualization) (Apple Silicon) or [QEMU](https://www.qemu.org/) (Intel) on macOS, and [QEMU](https://www.qemu.org/) on Linux and Windows. This provider lets you manage Lima resources declaratively with Infrastructure-as-Code.

## Requirements


| Requirement          | Minimum version            |
| -------------------- | -------------------------- |
| OpenTofu / Terraform | 1.x                        |
| Go                   | 1.27.4+ (for development)  |
| Lima                 | 2.3.0 (tested up to 2.3.1) |


The provider is built for macOS, Linux, and Windows hosts. Lima primarily targets macOS.

## Quick Start

### Provider configuration

```hcl
terraform {
  required_providers {
    lima = {
      source = "motim/lima"
    }
  }
}

provider "lima" {}
```

### Create a VM

```hcl
resource "lima_instance" "ubuntu" {
  name     = "my-vm"
  template = "template:ubuntu-24.04"
  cpus     = 2
  memory   = "4GiB"

  running = true
}
```

### Create a disk and attach it

```hcl
resource "lima_disk" "data" {
  name = "vm-data"
  size = "50GiB"
}

resource "lima_instance" "vm" {
  name     = "vm-with-disk"
  template = "template:ubuntu-24.04"
  cpus     = 2
  memory   = "4GiB"

  additional_disks = [
    {
      name        = lima_disk.data.name
      fs_type     = "ext4"
      mount       = true
      mount_point = "/data"
    },
  ]
}
```

### Create a custom network

```hcl
resource "lima_network" "custom" {
  name    = "my-network"
  mode    = "user-v2"
  gateway = "192.168.42.1/24"
}
```

## Remote hosts

Every resource and data source accepts a `host` attribute; it defaults to the
implicit `local` host. Declare remote hosts in the provider's `hosts` map and
reference them by name:

```hcl
provider "lima" {
  hosts = {
    ci = {
      host = "ci.example.com"
      user = "deploy"
    }
  }
}
```

The `lima_hosts` data source reports the configured names — drive `for_each`
fleets without hardcoded names:

```hcl
data "lima_hosts" "all" {}

resource "lima_instance" "ci_runner" {
  for_each = toset(data.lima_hosts.all.remote_names)

  host     = each.key
  name     = "ci-runner"
  template = "template:ubuntu"
}
```

Security delegates entirely to your SSH configuration: the provider runs
`ssh -o BatchMode=yes` (never prompts) and relies on `~/.ssh/config`, keys,
and agent. Changing a resource's `host` replaces it. See
[`examples/multi-host`](examples/multi-host) for a complete example.

Removing a host from the `hosts` map does not destroy its resources: plan and
apply fail with an actionable error until you re-add the host or remove the
resources from state (`terraform state rm <address>`). Remote VMs are never
touched automatically.

## Resources


| Resource        | Description                                                                                                                                          |
| --------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| `lima_instance` | Manage Lima virtual machines — create, clone (`clone_from`), in-place edit, start/stop (`running`), lifecycle commands (`lifecycle_command`), delete |
| `lima_disk`     | Create, resize, import, and delete Lima disks                                                                                                        |
| `lima_network`  | Manage Lima host networks                                                                                                                            |
| `lima_snapshot` | Create and delete Lima snapshots (QEMU with qcow2; plan-time warning on `vz`)                                                                        |


## Data Sources


| Data Source      | Description                                                                 |
| ---------------- | --------------------------------------------------------------------------- |
| `lima_host`      | Report host capabilities from `limactl info`                                |
| `lima_instances` | List all Lima instances on the host                                         |
| `lima_disks`     | List all Lima disks on the host                                             |
| `lima_networks`  | List all Lima networks on the host                                          |
| `lima_hosts`     | List the hosts configured in the provider (local + remotes), for `for_each` |
| `lima_templates` | List the host's Lima template catalogue with moving-target classification   |


## Provider Configuration


| Attribute               | Type          | Description                                                                                                                                         | Default                      |
| ----------------------- | ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------- |
| `limactl_path`          | `string`      | Path to the `limactl` binary                                                                                                                        | `limactl` on `PATH`          |
| `lima_home`             | `string`      | Lima home directory                                                                                                                                 | `$LIMA_HOME`, else `~/.lima` |
| `ssh_path`              | `string`      | Path to the `ssh` binary used for remote hosts                                                                                                      | `ssh` on `PATH`              |
| `environment`           | `map(string)` | Extra environment variables merged into every `limactl` invocation; the map wins over the inherited environment                                     | none                         |
| `hosts`                 | `map(object)` | Remote hosts managed over SSH, keyed by host name; each value takes `host` (required), `user`, `port`, `identity_file`, `limactl_path`, `lima_home` | none (local host only)       |
| `timeout_seconds`       | `number`      | Timeout for each Lima operation, in seconds                                                                                                         | `1200` (20m)                 |
| `start_timeout_seconds` | `number`      | Timeout for `limactl start`, in seconds                                                                                                             | `300` (5m)                   |


Each scalar attribute falls back to an environment variable when unset:
`TF_LIMA_LIMACTL_PATH`, `TF_LIMA_SSH_PATH`, `TF_LIMA_TIMEOUT_SECONDS`,
`TF_LIMA_START_TIMEOUT_SECONDS`, and Lima's own `LIMA_HOME` (for the local
host default only). Precedence: attribute > environment > default. An empty
environment value counts as unset; a malformed numeric value fails
configuration with a diagnostic. The `hosts` map has no environment
fallbacks — local environment values never leak into remote host resolution.

## Development

### Prerequisites

- Go 1.27.4+
- Lima 2.3.0+ (tested up to 2.3.1) with `limactl` on `PATH` (required for acceptance tests)

### Getting set up

```console
git clone <repository-url>
cd terraform-provider-lima
make build
make test_unit
```

Unit tests require no Lima installation and create no VMs.

### Make targets


| Target               | Description                                                                 |
| -------------------- | --------------------------------------------------------------------------- |
| `make build`         | Build binary to `bin/terraform-provider-lima`                               |
| `make lint`          | `gofmt` + `golangci-lint` (checks only, no auto-fix)                        |
| `make fix`           | `go mod tidy` + `gofmt -w` + `golangci-lint --fix`                          |
| `make update`        | Update dev tooling (Homebrew bundle, mise, Go modules)                      |
| `make version-sync`  | Sync pinned versions (Go, Lima's `maxTestedLimactlVersion`, submodule tags) |
| `make test_unit`     | Unit tests (race detector + coverage, fakes only, no VM required)           |
| `make test_acc`      | Acceptance tests only (spins up real VMs in isolated per-test Lima homes)   |
| `make test`          | Full suite: unit + acceptance                                               |
| `make docs`          | Regenerate `docs/` from `templates/` and the provider schema                |
| `make docs-check`    | Fail if `docs/` is not what `templates/` and the schema produce             |
| `make coverage_view` | Open coverage report in browser                                             |
| `make inspect`       | List `tf-lima-*` VMs, disks, and networks                                   |
| `make install`       | Build and copy to OpenTofu plugin directory                                 |
| `make uninstall`     | Clean, then remove the installed provider binary                            |
| `make clean_lima`    | Delete all `tf-lima-*` VMs/disks/networks                                   |
| `make clean`         | Full clean (bin + Lima resources + coverage + cache + misc)                 |


### Architecture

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

Key design rules:

- The Terraform layer **never** constructs command lines — resources depend only on `domain` service interfaces; `lima.Service` implements them.
- `main.go` is the only place concrete implementations are constructed (composition root).
- `limactl` is the public integration API. The provider never writes to `~/.lima/`, imports Lima's Go packages, or parses human-oriented CLI output.
- Resources take narrow `domain` service interfaces, injected via `provider.Client` — test doubles implement the same interfaces.
- `//nolint:` directives are strictly prohibited.

## Roadmap

See [`ROADMAP.md`](ROADMAP.md) for current priorities, completed features, and explicitly out-of-scope items.

## License

This project is licensed under the [MIT License](LICENSE.md).

## Contributing

Please read [`CONTRIBUTING.md`](CONTRIBUTING.md) before submitting pull requests. Open an issue for feature work before writing code.
