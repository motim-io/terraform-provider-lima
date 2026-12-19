# Snapshots example: a restore point before a risky change.
#
#   - the instance must use the QEMU backend with a qcow2 disk (Lima's
#     only snapshot support)
#   - vz instances (Virtualization.framework) return "unimplemented": the
#     provider emits a WARN in the plan and the apply fails with a clear hint
#   - restore (`limactl snapshot apply`) is an operational action, not
#     declarative state - run it manually:
#       limactl snapshot apply tf-lima-example-snapshot-demo --id <id>
#   - existing snapshots can be adopted with:
#       terraform import lima_snapshot.before_upgrade \
#         local/tf-lima-example-snapshot-demo/before-upgrade

terraform {
  required_providers {
    lima = {
      source = "motim/lima"
    }
  }
}

provider "lima" {}

resource "lima_instance" "snapshot_demo" {
  name = "tf-lima-example-snapshot-demo"

  # Snapshots require QEMU; the host's default template is usually vz
  # on Apple Silicon macOS, so force the backend.
  vm_type = "qemu"

  template = "template:alpine"
  cpus     = 2
  memory   = "2GiB"
  disk     = "10GiB"

  running = true
}

# One snapshot per resource: change `tag` or `instance` to replace it.
resource "lima_snapshot" "before_upgrade" {
  instance = lima_instance.snapshot_demo.name
  tag      = "before-upgrade"
}

# Second snapshot to demonstrate multiple points on the same disk.
resource "lima_snapshot" "before_config_change" {
  instance = lima_instance.snapshot_demo.name
  tag      = "before-config-change"
}

output "snapshot_id" {
  description = "Snapshot ID assigned by Lima (qcow2)."
  value       = lima_snapshot.before_upgrade.id
}

output "snapshot_created_at" {
  description = "Snapshot creation date (RFC3339), when reported."
  value       = lima_snapshot.before_upgrade.created_at
}