# Disks example: creation, resizing, and attaching to an instance.
#
#   - lima_disk creates a qcow2 (default format) or raw disk
#   - changing `size` resizes the disk in-place (`limactl disk resize`)
#   - `additional_disks` attaches the disk to the instance, with optional
#     formatting and mounting inside the guest
#
# Existing disks can be adopted with:
#   terraform import lima_disk.data local/tf-lima-example-disks-data

terraform {
  required_providers {
    lima = {
      source = "motim/lima"
    }
  }
}

provider "lima" {}

resource "lima_disk" "data" {
  name = "tf-lima-example-disks-data"
  size = "20GiB"
  # format is optional (default qcow2) and forces replacement when changed.
  format = "qcow2"
}

resource "lima_instance" "disks_demo" {
  name     = "tf-lima-example-disks-demo"
  template = "template:alpine"
  cpus     = 2
  memory   = "2GiB"
  disk     = "10GiB"

  running = true

  additional_disks = [
    {
      # Attaches the managed disk above.
      name = lima_disk.data.name

      # Formats (mkfs) and mounts inside the guest.
      fs_type     = "ext4"
      mount       = true
      mount_point = "/data"
    },
  ]
}

# Resizing is in-place: change the size and run apply again.
#
#   resource "lima_disk" "data" {
#     name = "tf-lima-example-disks-data"
#     size = "40GiB"   # resized from 20GiB to 40GiB
#   }
#
# Note: resizing only grows; shrinking is not supported
# (qemu-img cannot safely shrink qcow2).

output "disks_demo_size" {
  description = "Current size of the data disk."
  value       = lima_disk.data.size
}

output "disks_demo_dir" {
  description = "Directory of the disk on the host."
  value       = lima_disk.data.dir
}