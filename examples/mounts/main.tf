# Exemplo de mounts e port_forwards.
#
#   - monta um diretório do host dentro do guest (reverse-sshfs por padrão)
#   - monta outro em modo somente leitura
#   - encaminha portas individuais e faixas de portas do guest para o host
#
# Os mounts são aplicados via `limactl edit` quando a instância está parada;
# a resource orquestra stop → edit → restore do estado de energia.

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
      # Montagem padrão (reverse-sshfs): caminho do host e ponto de montagem.
      location    = "~/projects"
      mount_point = "/host-projects"
      writable    = true
    },
    {
      # Montagem somente leitura, sem ponto de montagem explícito
      # (Lima escolhe o padrão sob /mnt).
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
      # Faixa de portas: guest 3000-3010 → host 3000-3010.
      guest_port_range = [3000, 3010]
      host_port_range  = [3000, 3010]
      proto            = "tcp"
    },
  ]

  message = <<-EOT
    Os diretórios do host estão montados em /host-projects.
    A aplicação de exemplo na porta 8080 do guest está acessível
    em http://localhost:8080 no host.
  EOT
}

output "mounts_demo_mount_point" {
  description = "Ponto de montagem do diretório do host."
  value       = "/host-projects"
}