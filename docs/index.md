---
page_title: "Provider: Lima"
description: |-
  Manages Lima virtual machines, disks, networks, and snapshots on macOS,
  Linux, and Windows hosts through the limactl CLI.
---
<!--
  docs/index.md is generated from templates/index.md.tmpl plus the provider
  schema — edit the template, then run `make docs` (make docs-check fails if
  docs/index.md disagrees).

  The attribute reference for each resource and data source is generated from
  the provider schema, so it cannot drift from the code. The narrative below
  is hand-written in the template.
-->

# Lima Provider

Manages [Lima](https://lima-vm.io) virtual machines, disks, networks, and
snapshots declaratively on macOS, Linux, and Windows hosts — the local machine
plus any number of remote hosts reached over SSH.

Lima runs lightweight Linux virtual machines on macOS, Linux, and Windows —
using [Virtualization.framework](https://developer.apple.com/documentation/virtualization)
(`vz`, Apple Silicon) or [QEMU](https://www.qemu.org/) (`qemu`) on macOS, and
[QEMU](https://www.qemu.org/) (`qemu`) on Linux and Windows. This provider
orchestrates Lima exclusively through the supported `limactl` CLI lifecycle:
it never writes to `~/.lima/`, never imports Lima's Go packages, and never
parses human-oriented CLI tables.

> **Unofficial.** Not affiliated with, endorsed by, or supported by the Lima
> project or HashiCorp.

## Supported platforms

The provider manages Lima on macOS, Linux, and Windows hosts:

- **macOS** — [Virtualization.framework](https://developer.apple.com/documentation/virtualization)
  (`vz`, Apple Silicon) or [QEMU](https://www.qemu.org/) (`qemu`).
- **Linux** — [QEMU](https://www.qemu.org/) (`qemu`).
- **Windows** — [QEMU](https://www.qemu.org/) (`qemu`); no WSL required. The
  provider ships `windows/amd64` and `windows/arm64` artifacts.

Lima 2.3.0 or later is required.

## Example Usage

```terraform
terraform {
  required_providers {
    lima = {
      source = "motim/lima"
    }
  }
}

provider "lima" {}

resource "lima_instance" "ubuntu" {
  name     = "my-vm"
  template = "template:ubuntu"
  cpus     = 2
  memory   = "4GiB"

  # Start the VM on create so lifecycle on_create commands run on a booted
  # guest; set to false to keep it stopped.
  running = true
}
```

## Remote hosts

Every resource and data source accepts a `host` attribute; it defaults to the
implicit `local` host. Declare remote hosts in the provider's `hosts` map and
reference them by name:

```terraform
provider "lima" {
  hosts = {
    ci = {
      host = "ci.example.com"
      user = "deploy"
    }
  }
}

data "lima_hosts" "all" {}

resource "lima_instance" "ci_runner" {
  for_each = toset(data.lima_hosts.all.remote_names)

  host     = each.key
  name     = "ci-runner"
  template = "template:ubuntu"
}
```

SSH connections delegate entirely to your SSH configuration (the provider
passes `-o BatchMode=yes` and never prompts). See `examples/multi-host` in
the repository for a complete example.

Removing a host from the `hosts` map does not destroy its resources: plan and
apply fail with an actionable error until you re-add the host or remove the
resources from state (`terraform state rm <address>`). Remote VMs are never
touched automatically.

## Provider Configuration

| Attribute | Type | Description | Default |
|-----------|------|-------------|---------|
| `limactl_path` | `string` | Path to the `limactl` binary | `limactl` on `PATH` |
| `lima_home` | `string` | Lima home directory | `$LIMA_HOME`, else `~/.lima` |
| `ssh_path` | `string` | Path to the `ssh` binary used for remote hosts | `ssh` on `PATH` |
| `environment` | `map(string)` | Extra environment variables merged into every `limactl` invocation; the map wins over the inherited environment | none |
| `hosts` | `map(object)` | Remote hosts managed over SSH, keyed by host name; each value takes `host` (required), `user`, `port`, `identity_file`, `limactl_path`, `lima_home` | none (local host only) |
| `timeout_seconds` | `number` | Timeout for each Lima operation, in seconds | `1200` (20m) |
| `start_timeout_seconds` | `number` | Timeout for `limactl start`, in seconds | `300` (5m) |
| `default_timeout` | `string` | Provider-wide default for resource `timeouts` blocks, as a Go duration string such as `"20m"` | none |
| `name_prefix` | `string` | Prefix prepended to the `name` of every managed instance to form the real Lima instance name; disk names are not prefixed | none (empty) |

Each scalar attribute except `default_timeout` falls back to an environment variable when unset:
`TF_LIMA_LIMACTL_PATH`, `TF_LIMA_SSH_PATH`, `TF_LIMA_TIMEOUT_SECONDS`,
`TF_LIMA_START_TIMEOUT_SECONDS`, `TF_LIMA_NAME_PREFIX`, and Lima's own `LIMA_HOME` (for the local
host default only). Precedence: attribute > environment > default. An empty
environment value counts as unset; a malformed numeric value fails
configuration with a diagnostic. The `hosts` map has no environment
fallbacks — local environment values never leak into remote host resolution.

The `name_prefix` is applied by the provider only: Lima and the domain services
always see the real (prefixed) instance name, while configuration and state keep
the logical name you write. Import IDs are always the real Lima name, prefix
included; on import the prefix is stripped so the recorded `name` matches the
configuration and the import round-trips. A prefix must not contain `/`, `:`, or
whitespace. Disk, network, and snapshot names are never prefixed.

Each resource also accepts a `timeouts` block (`create`, `read`, `update`,
`delete`) that overrides the timeout for that operation. Precedence: resource
`timeouts` block > provider `default_timeout` > built-in per-operation default.

## Requirements

| Requirement | Minimum version |
|-------------|-----------------|
| OpenTofu / Terraform | 1.x |
| Lima | 2.3.0 (tested up to 2.3.1) |

The provider is built for macOS, Linux, and Windows hosts; Lima primarily
targets macOS.

## Snapshot Support Caveat

`lima_snapshot` manages snapshots through `limactl snapshot create` /
`limactl snapshot delete`. Snapshot support depends on the VM backend:

- **`qemu` with a qcow2 disk** — supported. This is the only backend Lima
  ships with snapshot support.
- **`vz` (Virtualization.framework)** — not supported. The driver reports
  `unimplemented` for every snapshot operation. The provider emits a plan-time
  warning when the target instance runs on `vz`, and applying the resource
  fails with a hint pointing at the supported configuration.
- **Snapshot restore** (`limactl snapshot apply`) is an operational action,
  not declarative state, and is deliberately not modeled. Restore manually
  with `limactl snapshot apply <instance> --id <id>` when needed.

Snapshot tags are not required to be unique by Lima. When duplicate tags
exist, the provider resolves the tag to the most recently created snapshot;
if no creation times are reported, the lookup fails as ambiguous rather than
picking arbitrarily.

## Versioning

This provider is in its `0.x` line, where a **minor** bump may change the
schema in a breaking way. Pin the patch range (`~> 0.1.0`) until a `1.0`
release, the same way Terraform and OpenTofu document provider versioning.