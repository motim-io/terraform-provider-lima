# terraform-provider-lima

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

An [OpenTofu](https://opentofu.org) / [Terraform](https://www.terraform.io) provider for managing [Lima](https://lima-vm.io) virtual machines, disks, and networks on macOS hosts.

Lima runs lightweight Linux virtual machines on macOS using [Virtualization.framework](https://developer.apple.com/documentation/virtualization) (Apple Silicon) or [QEMU](https://www.qemu.org/) (Intel). This provider lets you manage Lima resources declaratively with Infrastructure-as-Code.

**Published at:** `registry.opentofu.org/motim/lima`

## Requirements

| Requirement | Minimum version |
|-------------|-----------------|
| OpenTofu / Terraform | 1.x |
| Go | 1.27.3+ (for development) |
| Lima | 2.2.1 |

The provider is built for macOS hosts. Lima itself only runs on macOS.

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
  template = "ubuntu-24.04"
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
  name             = "vm-with-disk"
  template         = "ubuntu-24.04"
  cpus             = 2
  memory           = "4GiB"
  additional_disks = [lima_disk.data.name]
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

## Resources

| Resource | Description |
|----------|-------------|
| [`lima_instance`](https://registry.opentofu.org/providers/motim/lima/resources/lima-instance) | Manage Lima virtual machines — create, clone, edit, delete |
| [`lima_disk`](https://registry.opentofu.org/providers/motim/lima/resources/lima-disk) | Create, resize, import, and delete Lima disks |
| [`lima_network`](https://registry.opentofu.org/providers/motim/lima/resources/lima-network) | Manage Lima host networks |

## Data Sources

| Data Source | Description |
|-------------|-------------|
| [`lima_instance`](https://registry.opentofu.org/providers/motim/lima/data-sources/lima-instance) | Read an existing Lima instance |
| [`lima_instances`](https://registry.opentofu.org/providers/motim/lima/data-sources/lima-instances) | List all Lima instances |
| [`lima_host`](https://registry.opentofu.org/providers/motim/lima/data-sources/lima-host) | Report host info (arch, Lima version) |
| [`lima_network`](https://registry.opentofu.org/providers/motim/lima/data-sources/lima-network) | Read a Lima network |
| [`lima_disk`](https://registry.opentofu.org/providers/motim/lima/data-sources/lima-disk) | Read a Lima disk |
| [`lima_inspect`](https://registry.opentofu.org/providers/motim/lima/data-sources/lima-inspect) | Inspect an instance's full configuration |

## Provider Configuration

| Attribute | Type | Description | Environment Variable |
|-----------|------|-------------|---------------------|
| `limactl_path` | `string` | Path to the `limactl` binary | `LIMA_PROVIDER_LIMACTL_PATH` |
| `home` | `string` | Value for `LIMA_HOME` | `LIMA_HOME` |
| `name_prefix` | `string` | Prefix applied to every instance name | `LIMA_PROVIDER_NAME_PREFIX` |
| `environment` | `map(string)` | Additional env vars for `limactl` invocations | — |
| `default_timeout` | `string` | Default operation timeout (e.g. `"20m"`) | `LIMA_PROVIDER_DEFAULT_TIMEOUT` |

## Development

### Prerequisites

- Go 1.27.3+
- Lima 2.2.1 with `limactl` on `PATH` (required for acceptance tests)

### Getting set up

```console
git clone <repository-url>
cd terraform-provider-lima
make build
make test_unit
```

Unit tests require no Lima installation and create no VMs.

### Make targets

| Target | Description |
|--------|-------------|
| `make build` | Build binary to `bin/terraform-provider-lima` |
| `make lint` | `gofmt` + `golangci-lint` with auto-fix |
| `make test_unit` | Unit tests (race detector + coverage, no VM required) |
| `make test` | Acceptance tests (`TF_ACC=1`, spins up real VMs) |
| `make cover_view` | Open coverage report in browser |
| `make install` | Build and copy to OpenTofu plugin directory |
| `make clean_lima` | Delete all `tf-lima-*` VMs/disks/networks |
| `make clean` | Full clean (bin + Lima test artifacts) |

### Architecture

The provider follows a layered architecture:

```
Terraform provider / resource / data source     internal/provider
                    ↓
limactl CLI adapter + service + flag builders   internal/lima
                    ↓
pure utilities                                  internal/helpers
```

Key design rules:

- The Terraform layer **never** constructs command lines — it uses `lima.Limactl` and `lima.Service`.
- `limactl` is the public integration API. The provider never writes to `~/.lima/`, imports Lima's Go packages, or parses human-oriented CLI output.
- Resources embed `lima.ResourceClient` for testability with fake clients.
- `//nolint:` directives are strictly prohibited.

## Roadmap

See [`ROADMAP.md`](ROADMAP.md) for current priorities, completed features, and explicitly out-of-scope items.

## License

This project is licensed under the [MIT License](LICENSE).

## Contributing

Please read [`CONTRIBUTING.md`](CONTRIBUTING.md) before submitting pull requests. Open an issue for feature work before writing code.
