# Exemplo multi-host: um provider gerenciando o host local e hosts remotes
# via SSH.
#
#   - hosts: mapa de hosts remotes declarados no provider (o host local
#     implícito não precisa de entrada)
#   - data.lima_hosts: nomes de todos os hosts configurados — drive o
#     for_each sem nomes hardcoded
#   - host: atributo de cada recurso e data source; o default é o host
#     local ("local")
#   - segurança: a conexão SSH delega inteiramente para a sua configuração
#     SSH (~/.ssh/config); o provider passa -o BatchMode=yes e nunca pede
#     senha interativa
#
# Requer limactl instalado no host macOS (local) e SSH não-interativo
# configurado para cada host remote.

terraform {
  required_providers {
    lima = {
      source = "motim/lima"
    }
  }
}

provider "lima" {
  hosts = {
    ci = {
      host = "ci.example.com"
      user = "deploy"
    }
    web = {
      host = "web.example.com"
      user = "deploy"
      port = 2222
    }
  }
}

# Todos os hosts configurados: names inclui "local" + os remotes;
# remote_names traz só os remotes — ideal para drives de for_each.
data "lima_hosts" "all" {}

# Uma instância por host remote — sem nomes hardcoded. Cada host mantém
# seu próprio namespace de instâncias.
resource "lima_instance" "remote_runner" {
  for_each = toset(data.lima_hosts.all.remote_names)

  host     = each.key
  name     = "tf-lima-example-multi-host-${each.key}"
  template = "template:alpine"
  cpus     = 2
  memory   = "2GiB"

  running = false
}

# O host local funciona exatamente como antes: host omitido = "local".
resource "lima_instance" "local_playground" {
  name     = "tf-lima-example-multi-host-local"
  template = "template:alpine"
  cpus     = 2
  memory   = "2GiB"

  running = false
}

# Data sources também aceitam host: inspecione um host remoto.
data "lima_instances" "ci" {
  host = "ci"
}

output "remote_host_names" {
  description = "Nomes dos hosts remotes declarados no provider."
  value       = data.lima_hosts.all.remote_names
}

output "local_playground_status" {
  description = "Status da instância no host local."
  value       = lima_instance.local_playground.status
}