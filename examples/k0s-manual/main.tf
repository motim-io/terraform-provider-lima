# Uses a fully local Lima config with no built-in template.

# --- Network ---

resource "lima_network" "network" {
  name    = "${var.cluster_name}-net"
  mode    = "user-v2"
  gateway = "192.168.99.1/24"
}

# --- Disks ---

resource "lima_disk" "controller_data_disk" {
  name = "${var.cluster_name}-data"
  size = 4
}

resource "lima_disk" "controller_logs_disk" {
  name = "${var.cluster_name}-logs"
  size = 2
}

# --- VM ---

resource "lima_vm" "controller_vm" {
  name     = "${var.cluster_name}-controller"

  cpus    = 2
  memory  = "4GiG"
  disk    = "1GiG"

  network = [lima_network.network.name]

  additional_disks = [
    lima_disk.controller_data_disk.name,
    lima_disk.controller_data_disk.name,
  ]
}
