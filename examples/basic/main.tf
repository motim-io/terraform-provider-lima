# Exemplo básico: uma instância Lima mínima + saídas de SSH.
#
#   - instância Alpine com template oficial
#   - iniciada (running = true) para que os comandos on_create rodem
#   - saídas com endereço SSH, porta local e status
#
# Requer limactl instalado no host macOS.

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

  # true liga a VM na criação (on_create roda em guest iniciado);
  # false a mantém desligada.
  running = true

  # Inicia a VM automaticamente quando o host liga.
  autostart = false

  # Protege contra `terraform destroy` acidental.
  protected = false

  message = <<-EOT
    Instância de exemplo. Conecte-se com:
      ssh -F {{.SSHConfigFile}} {{.Name}}
  EOT
}

output "basic_ssh_address" {
  description = "Endereço SSH da instância."
  value       = lima_instance.basic_web.ssh_address
}

output "basic_ssh_local_port" {
  description = "Porta local de túnel SSH para a instância."
  value       = lima_instance.basic_web.ssh_local_port
}

output "basic_status" {
  description = "Status atual da instância (Running, Stopped, ...)."
  value       = lima_instance.basic_web.status
}