# Basic example: a minimal Lima instance + SSH outputs.
#
#   - Alpine instance with the official template
#   - started (running = true) so the on_create commands run
#   - outputs with the SSH address, local port, and status
#
# Requires limactl installed on the macOS host.

terraform {
  required_providers {
    lima = {
      source = "motim/lima"
    }
  }
}

provider "lima" {}

resource "lima_instance" "basic_web" {
  name     = "tf-lima-example-basic-web"
  template = "template:alpine"
  cpus     = 2
  memory   = "2GiB"
  disk     = "10GiB"

  # true turns the VM on at creation (on_create runs in a started guest);
  # false keeps it off.
  running = true

  # Starts the VM automatically when the host boots.
  autostart = false

  # Protects against accidental `terraform destroy`.
  protected = false

  message = <<-EOT
    Example instance. Connect with:
      ssh -F {{.SSHConfigFile}} {{.Name}}
  EOT
}

output "basic_ssh_address" {
  description = "SSH address of the instance."
  value       = lima_instance.basic_web.ssh_address
}

output "basic_ssh_local_port" {
  description = "Local SSH tunnel port for the instance."
  value       = lima_instance.basic_web.ssh_local_port
}

output "basic_status" {
  description = "Current status of the instance (Running, Stopped, ...)."
  value       = lima_instance.basic_web.status
}