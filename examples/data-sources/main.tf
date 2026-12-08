# Exemplo de data sources: inspeção do host Lima sem criar nada.
#
#   - lima_host: versão do limactl, home, tipos de VM suportados,
#     SO/arquitetura do host e templates disponíveis
#   - lima_instances: todas as instâncias existentes no host
#   - lima_disks: todos os discos (inclusive os primários das instâncias)
#   - lima_networks: todas as redes criadas
#   - lima_templates: catálogo de templates com classificação de moving
#     targets (templates pelados como ubuntu mudam com o tempo; os
#     versionados como ubuntu-24.04 são pinados)
#
# Úteis para dashboards, validações pré-apply e diagnóstico.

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

# Catálogo de templates filtrado por prefixo: ubuntu é um moving target
# (Lima o atualiza com o tempo); prefira um irmão versionado pinado
# (ubuntu-24.04) para planos reprodutíveis.
data "lima_templates" "available" {
  name_prefix = "ubuntu"
}

output "host_limactl_version" {
  description = "Versão do limactl instalada no host."
  value       = data.lima_host.current.version
}

output "host_supported_vm_types" {
  description = "Tipos de VM suportados pelo host (qemu, vz, wsl2)."
  value       = data.lima_host.current.vm_types
}

output "host_templates" {
  description = "Templates Lima disponíveis no host."
  value       = [for t in data.lima_host.current.templates : t.name]
}

output "instance_names" {
  description = "Nomes de todas as instâncias no host."
  value       = [for i in data.lima_instances.all.instances : i.name]
}

output "instance_statuses" {
  description = "Mapa nome → status de cada instância."
  value       = { for i in data.lima_instances.all.instances : i.name => i.status }
}

output "disk_count" {
  description = "Total de discos no host."
  value       = data.lima_disks.all.total_count
}

output "network_names" {
  description = "Nomes de todas as redes no host."
  value       = [for n in data.lima_networks.all.networks : n.name]
}

output "ubuntu_templates" {
  description = "Templates ubuntu com classificação de moving target."
  value       = data.lima_templates.available.templates
}