# Mounts and port_forwards example.
#
#   - mounts a host directory inside the guest (reverse-sshfs by default)
#   - mounts another one in read-only mode
#   - forwards individual ports and port ranges from the guest to the host
#
# Mounts are applied via `limactl edit` when the instance is stopped;
# the resource orchestrates stop -> edit -> restore of the power state.

terraform {
  required_providers {
    lima = {
      source = "motim/lima"
    }
  }
}

provider "lima" {}

resource "lima_instance" "mounts_demo" {
  name     = "tf-lima-example-mounts-demo"
  template = "template:alpine"
  cpus     = 2
  memory   = "2GiB"
  disk     = "10GiB"

  running = true

  mounts = [
    {
      # Default mount (reverse-sshfs): host path and mount point.
      location    = "~/projects"
      mount_point = "/host-projects"
      writable    = true
    },
    {
      # Read-only mount, without an explicit mount point
      # (Lima picks the default under /mnt).
      location = "/Users"
    },
  ]

  port_forwards = [
    {
      guest_port = 8080
      host_port  = 8080
      proto      = "tcp"
    },
    {
      # Port range: guest 3000-3010 -> host 3000-3010.
      guest_port_range = [3000, 3010]
      host_port_range  = [3000, 3010]
      proto            = "tcp"
    },
  ]

  message = <<-EOT
    The host directories are mounted at /host-projects.
    The example application on guest port 8080 is reachable
    at http://localhost:8080 on the host.
  EOT
}

output "mounts_demo_mount_point" {
  description = "Mount point of the host directory."
  value       = "/host-projects"
}