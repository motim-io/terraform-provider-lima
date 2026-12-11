# Data sources example: inspecting the Lima host without creating anything.
#
#   - lima_host: limactl version, home, supported VM types,
#     host OS/architecture, and available templates
#   - lima_instances: all existing instances on the host
#   - lima_disks: all disks (including the instances' primary ones)
#   - lima_networks: all created networks
#   - lima_templates: template catalog with moving-target classification
#     (bare templates like ubuntu change over time; versioned ones like
#     ubuntu-24.04 are pinned)
#
# Useful for dashboards, pre-apply validations, and diagnostics.

terraform {
  required_providers {
    lima = {
      source = "motim/lima"
    }
  }
}

provider "lima" {}

data "lima_host" "current" {}

data "lima_instances" "all" {}

data "lima_disks" "all" {}

data "lima_networks" "all" {}

# Template catalog filtered by prefix: ubuntu is a moving target
# (Lima updates it over time); prefer a pinned versioned sibling
# (ubuntu-24.04) for reproducible plans.
data "lima_templates" "available" {
  name_prefix = "ubuntu"
}

output "host_limactl_version" {
  description = "limactl version installed on the host."
  value       = data.lima_host.current.version
}

output "host_supported_vm_types" {
  description = "VM types supported by the host (qemu, vz, wsl2)."
  value       = data.lima_host.current.vm_types
}

output "host_templates" {
  description = "Lima templates available on the host."
  value       = [for t in data.lima_host.current.templates : t.name]
}

output "instance_names" {
  description = "Names of all instances on the host."
  value       = [for i in data.lima_instances.all.instances : i.name]
}

output "instance_statuses" {
  description = "Map of name -> status for each instance."
  value       = { for i in data.lima_instances.all.instances : i.name => i.status }
}

output "disk_count" {
  description = "Total number of disks on the host."
  value       = data.lima_disks.all.total_count
}

output "network_names" {
  description = "Names of all networks on the host."
  value       = [for n in data.lima_networks.all.networks : n.name]
}

output "ubuntu_templates" {
  description = "Ubuntu templates with moving-target classification."
  value       = data.lima_templates.available.templates
}