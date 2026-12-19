# Multi-host example: one provider managing the local host and remote hosts
# over SSH.
#
#   - hosts: map of remote hosts declared in the provider (the implicit
#     local host needs no entry)
#   - data.lima_hosts: names of all configured hosts - drive the for_each
#     without hardcoded names
#   - host: attribute of every resource and data source; the default is
#     the local host ("local")
#   - security: the SSH connection delegates entirely to your SSH
#     configuration (~/.ssh/config); the provider passes -o BatchMode=yes
#     and never prompts for an interactive password
#
# Requires limactl installed on the macOS host (local) and non-interactive
# SSH configured for each remote host.

terraform {
  required_providers {
    lima = {
      source = "motim/lima"
    }
  }
}

provider "lima" {
  hosts = {
    ci = {
      host = "ci.example.com"
      user = "deploy"
    }
    web = {
      host = "web.example.com"
      user = "deploy"
      port = 2222
    }
  }
}

# All configured hosts: names includes "local" + the remotes;
# remote_names returns only the remotes - ideal for driving for_each.
data "lima_hosts" "all" {}

# One instance per remote host - no hardcoded names. Each host keeps
# its own instance namespace.
resource "lima_instance" "remote_runner" {
  for_each = toset(data.lima_hosts.all.remote_names)

  host     = each.key
  name     = "tf-lima-example-multi-host-${each.key}"
  template = "template:alpine"
  cpus     = 2
  memory   = "2GiB"

  running = false
}

# The local host works exactly as before: omitted host = "local".
resource "lima_instance" "local_playground" {
  name     = "tf-lima-example-multi-host-local"
  template = "template:alpine"
  cpus     = 2
  memory   = "2GiB"

  running = false
}

# Data sources also accept host: inspect a remote host.
data "lima_instances" "ci" {
  host = "ci"
}

output "remote_host_names" {
  description = "Names of the remote hosts declared in the provider."
  value       = data.lima_hosts.all.remote_names
}

output "local_playground_status" {
  description = "Status of the instance on the local host."
  value       = lima_instance.local_playground.status
}