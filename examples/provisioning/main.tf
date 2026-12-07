# Exemplo de provisionamento e probes.
#
#   - provision mode "system": script executado como root na primeira criação
#   - provision mode "user": script executado como usuário padrão do guest
#   - provision a partir de arquivo remoto (file.url + digest opcional)
#   - provision mode "data": grava conteúdo em um arquivo do guest
#   - probe de readiness que atrasa o "finish" até o serviço subir
#
# Provisioners rodam uma única vez, na criação/edição da instância — não são
# um executador por apply. Para rodar comandos a cada atualização, use
# `lifecycle_command` (on_create / on_update).

terraform {
  required_providers {
    lima = {
      source = "motim/lima"
    }
  }
}

provider "lima" {}

resource "lima_instance" "provisioning_demo" {
  name     = "tf-lima-example-provisioning-demo"
  template = "template:alpine"
  cpus     = 2
  memory   = "2GiB"
  disk     = "10GiB"

  running = true

  provision = [
    {
      # Script de sistema: roda como root antes do usuário.
      mode   = "system"
      script = <<-EOT
        #!/bin/sh
        set -eu
        apk add --no-cache nginx
        rc-update add nginx default
      EOT
    },
    {
      # Script de usuário: roda como o usuário padrão do guest.
      mode   = "user"
      script = <<-EOT
        #!/bin/sh
        set -eu
        mkdir -p ~/app
        echo "provisioned at $(date)" > ~/app/READY
      EOT
    },
    {
      # Arquivo remoto com verificação de integridade opcional.
      mode = "system"
      file = {
        url    = "https://example.com/scripts/setup.sh"
        digest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
      }
    },
    {
      # Grava conteúdo direto em um arquivo do guest.
      mode      = "data"
      content   = "server {\n    listen 8080;\n}\n"
      path      = "/etc/nginx/http.d/app.conf"
      overwrite = true
    },
  ]

  probes = [
    {
      mode        = "readiness"
      description = "nginx respondendo na porta 80"
      script      = <<-EOT
        #!/bin/sh
        timeout 60 sh -c 'until wget -q -O /dev/null http://127.0.0.1:80/; do sleep 2; done'
      EOT
      hint        = <<-EOT
        O nginx ainda não respondeu. Verifique com:
          limactl shell tf-lima-example-provisioning-demo
      EOT
    },
  ]
}

output "provisioning_demo_status" {
  description = "Status da instância após o provisionamento."
  value       = lima_instance.provisioning_demo.status
}