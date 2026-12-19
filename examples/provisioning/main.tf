# Provisioning and probes example.
#
#   - provision mode "system": script run as root on first creation
#   - provision mode "user": script run as the guest's default user
#   - provision from a remote file (file.url + optional digest)
#   - provision mode "data": writes content to a file in the guest
#   - readiness probe that delays "finish" until the service is up
#
# Provisioners run only once, on instance creation/edit - they are not
# a per-apply executor. To run commands on every update, use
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
      # System script: runs as root before the user.
      mode   = "system"
      script = <<-EOT
        #!/bin/sh
        set -eu
        apk add --no-cache nginx
        rc-update add nginx default
      EOT
    },
    {
      # User script: runs as the guest's default user.
      mode   = "user"
      script = <<-EOT
        #!/bin/sh
        set -eu
        mkdir -p ~/app
        echo "provisioned at $(date)" > ~/app/READY
      EOT
    },
    {
      # Remote file with optional integrity verification.
      mode = "system"
      file = {
        url    = "https://example.com/scripts/setup.sh"
        digest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
      }
    },
    {
      # Writes content directly to a file in the guest.
      mode      = "data"
      content   = "server {\n    listen 8080;\n}\n"
      path      = "/etc/nginx/http.d/app.conf"
      overwrite = true
    },
  ]

  probes = [
    {
      mode        = "readiness"
      description = "nginx responding on port 80"
      script      = <<-EOT
        #!/bin/sh
        timeout 60 sh -c 'until wget -q -O /dev/null http://127.0.0.1:80/; do sleep 2; done'
      EOT
      hint        = <<-EOT
        nginx has not responded yet. Check with:
          limactl shell tf-lima-example-provisioning-demo
      EOT
    },
  ]
}

output "provisioning_demo_status" {
  description = "Status of the instance after provisioning."
  value       = lima_instance.provisioning_demo.status
}