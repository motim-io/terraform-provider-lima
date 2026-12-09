# Exemplo de discos: criação, redimensionamento e anexação a uma instância.
#
#   - lima_disk cria um disco qcow2 (formato padrão) ou raw
#   - mudar `size` redimensiona o disco in-place (`limactl disk resize`)
#   - `additional_disks` anexa o disco à instância, com formatação e
#     montagem opcionais dentro do guest
#
# Discos existentes podem ser adotados com:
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
  # format é opcional (padrão qcow2) e força substituição ao mudar.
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
      # Anexa o disco gerenciado acima.
      name = lima_disk.data.name

      # Formata (mkfs) e monta dentro do guest.
      fs_type     = "ext4"
      mount       = true
      mount_point = "/data"
    },
  ]
}

# O redimensionamento é in-place: troque o size e rode apply novamente.
#
#   resource "lima_disk" "data" {
#     name = "tf-lima-example-disks-data"
#     size = "40GiB"   # redimensionado de 20GiB → 40GiB
#   }
#
# Observação: o redimensionamento só cresce; encolher não é suportado
# (qemu-img não encolhe qcow2 com segurança).

output "disks_demo_size" {
  description = "Tamanho atual do disco de dados."
  value       = lima_disk.data.size
}

output "disks_demo_dir" {
  description = "Diretório do disco no host."
  value       = lima_disk.data.dir
}