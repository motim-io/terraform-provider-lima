# Security policy

This is an open-source provider for managing Lima virtual machines. Please report
security concerns responsibly.

## Reporting a vulnerability

Please report suspected security vulnerabilities privately rather than in a
public issue:

- Open a [GitHub security advisory](https://github.com/motim-ops/terraform-provider-lima/security/advisories/new)
- Email the maintainers directly

Include the provider version, the Lima version, your host platform, and a
configuration that reproduces the problem. Please redact any real credentials
from it first.

## What is in scope

This provider executes a local binary and generates configuration that Lima
consumes, so the interesting surfaces are:

- **Command execution.** Arguments are passed as separate tokens to
  `exec.CommandContext`; no shell is involved. A way to make the provider
  invoke something other than the configured `limactl`, or to inject an
  argument through an attribute value, is in scope.
- **Generated configuration.** The provider writes a YAML document for
  `limactl create`. A way to make that file readable by another user, or to
  leave it behind after an apply, is in scope.
- **Diagnostics and logs.** `config`, `config_overrides` and
  `provisions.script` may hold secrets. Sensitive environment values are
  redacted at the CLI layer. A path that leaks any of that into a diagnostic
  or log line is in scope.
- **State contents.** State holds host paths, the instance directory, SSH host
  and port, hostname and a configuration hash. Private key material is never
  read or stored — `ssh_config` is a file path. Key material appearing in state
  is in scope.

## What is not in scope

- Vulnerabilities in Lima itself. Please report those to
  [lima-vm/lima](https://github.com/lima-vm/lima/security).
- Vulnerabilities in Terraform or OpenTofu.
- The fact that Terraform state contains host paths and connection metadata.
  That is documented, and the remedy is
  [encrypted remote state](https://developer.hashicorp.com/terraform/language/configuring-encrypted-state).
- Anything requiring the attacker to already control the machine running
  `terraform apply`. The provider runs local commands as the invoking user by
  design.

## Supported versions

Only the **latest released version** is supported. While the provider is
pre-1.0 there are no backports: a fix lands on `main` and ships in the next
release, so upgrading is the remedy.
