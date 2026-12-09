# Exemplo de snapshots: ponto de restauração antes de uma mudança arriscada.
#
#   - a instância precisa usar o backend QEMU com disco qcow2 (o único
#     suporte a snapshots do Lima)
#   - instances vz (Virtualization.framework) retornam "unimplemented": o
#     provider emite um WARN no plano e o apply falha com uma dica clara
#   - o restore (`limactl snapshot apply`) é uma ação operacional, não
#     estado declarativo — rode manualmente:
#       limactl snapshot apply tf-lima-example-snapshot-demo --id <id>
#   - snapshots existentes podem ser adotados com:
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

  # Snapshots exigem QEMU; o template padrão do host costuma ser vz
  # em macOS Apple Silicon, então force o backend.
  vm_type = "qemu"

  template = "template:alpine"
  cpus     = 2
  memory   = "2GiB"
  disk     = "10GiB"

  running = true
}

# Um snapshot por recurso: mude `tag` ou `instance` para substituí-lo.
resource "lima_snapshot" "before_upgrade" {
  instance = lima_instance.snapshot_demo.name
  tag      = "before-upgrade"
}

# Segundo snapshot para demonstrar múltiplos pontos no mesmo disco.
resource "lima_snapshot" "before_config_change" {
  instance = lima_instance.snapshot_demo.name
  tag      = "before-config-change"
}

output "snapshot_id" {
  description = "ID do snapshot atribuído pelo Lima (qcow2)."
  value       = lima_snapshot.before_upgrade.id
}

output "snapshot_created_at" {
  description = "Data de criação do snapshot (RFC3339), quando reportada."
  value       = lima_snapshot.before_upgrade.created_at
}