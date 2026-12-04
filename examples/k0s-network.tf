# 4 instancias em 1 rede, com 3 discos (um por instância Alpine+k0s).
#
#   - rede "network 1" (user-v2): tf-lima-network-1
#   - instâncias 1–3: Alpine + k0s single-node na network 1, cada uma com um disco adicional
#   - instância 4: Alpine puro na network 1
#
# Requer limactl instalado e autenticado com o host macOS. Instâncias 1–3
# recebem containerd desativado pelo template oficial "alpine" (k0s gerencia
# o containerd), e recebem um script provision que instala e inicia o k0s.

terraform {
  required_providers {
    lima = {
      source = "motim/lima"
    }
  }
}

provider "lima" {}

# ---------------------------------------------------------------------------
# Redes
# ---------------------------------------------------------------------------

resource "lima_network" "network_1" {
  name = "tf-lima-network-1"
  mode = "user-v2"
}

# ---------------------------------------------------------------------------
# Discos adicionais (um por instância k0s)
# ---------------------------------------------------------------------------

resource "lima_disk" "instance_1_disk" {
  name = "tf-lima-disk-1"
  size = "20GiB"
}

resource "lima_disk" "instance_2_disk" {
  name = "tf-lima-disk-2"
  size = "20GiB"
}

resource "lima_disk" "instance_3_disk" {
  name = "tf-lima-disk-3"
  size = "20GiB"
}

# ---------------------------------------------------------------------------
# Instâncias 1–3: Alpine + k0s (single-node) na network 1
#
# O conteúdo de `config` é YAML cru do Lima: o router mescla-o por cima do
# template "alpine" (que já desabilita o containerd de Lima — k0s traz o
# próprio, e Alpine não tem systemd).
# ---------------------------------------------------------------------------

resource "lima_instance" "instance_1" {
  name     = "tf-lima-instance-1"
  template = "template:alpine"
  cpus     = 2
  memory   = "4GiB"
  disk     = "20GiB"

  config = <<-YAML
    provision:
      - mode: system
        script: |
          #!/bin/sh
          set -eu
          apk add --no-cache curl ca-certificates
          curl -sfL https://get.k0s.sh -o /tmp/k0s-install.sh
          sh /tmp/k0s-install.sh
          if ! rc-service k0scontroller status >/dev/null 2>&1; then
            k0s install controller --single
          fi
          rc-service k0scontroller start
    probes:
      - description: "k0s to be running"
        script: |
          #!/bin/sh
          if ! timeout 30 sh -c "until test -f /var/lib/k0s/pki/admin.conf; do sleep 3; done"; then
            echo >&2 "k0s kubeconfig file has not yet been created"
            exit 1
          fi
        hint: |
          The k0s control plane is not ready yet.
          Inspect the VM with "limactl shell <name>" to debug.
    networks:
      - lima: tf-lima-network-1
    additionalDisks:
      - name: tf-lima-disk-1
    copyToHost:
      - guest: "/var/lib/k0s/pki/admin.conf"
        host: "{{.Dir}}/copied-from-guest/kubeconfig.yaml"
        deleteOnStop: true
    message: |
      To run kubectl on the host (assumes kubectl is installed), run the following commands:
      --------
      export KUBECONFIG="{{.Dir}}/copied-from-guest/kubeconfig.yaml"
      kubectl ...
      --------
  YAML

  depends_on = [
    lima_network.network_1,
    lima_disk.instance_1_disk,
  ]
}

resource "lima_instance" "instance_2" {
  name     = "tf-lima-instance-2"
  template = "template:alpine"
  cpus     = 2
  memory   = "4GiB"
  disk     = "20GiB"

  config = <<-YAML
    provision:
      - mode: system
        script: |
          #!/bin/sh
          set -eu
          apk add --no-cache curl ca-certificates
          curl -sfL https://get.k0s.sh -o /tmp/k0s-install.sh
          sh /tmp/k0s-install.sh
          if ! rc-service k0scontroller status >/dev/null 2>&1; then
            k0s install controller --single
          fi
          rc-service k0scontroller start
    probes:
      - description: "k0s to be running"
        script: |
          #!/bin/sh
          if ! timeout 30 sh -c "until test -f /var/lib/k0s/pki/admin.conf; do sleep 3; done"; then
            echo >&2 "k0s kubeconfig file has not yet been created"
            exit 1
          fi
        hint: |
          The k0s control plane is not ready yet.
          Inspect the VM with "limactl shell <name>" to debug.
    networks:
      - lima: tf-lima-network-1
    additionalDisks:
      - name: tf-lima-disk-2
    copyToHost:
      - guest: "/var/lib/k0s/pki/admin.conf"
        host: "{{.Dir}}/copied-from-guest/kubeconfig.yaml"
        deleteOnStop: true
    message: |
      To run kubectl on the host (assumes kubectl is installed), run the following commands:
      --------
      export KUBECONFIG="{{.Dir}}/copied-from-guest/kubeconfig.yaml"
      kubectl ...
      --------
  YAML

  depends_on = [
    lima_network.network_1,
    lima_disk.instance_2_disk,
  ]
}

resource "lima_instance" "instance_3" {
  name     = "tf-lima-instance-3"
  template = "template:alpine"
  cpus     = 2
  memory   = "4GiB"
  disk     = "20GiB"

  config = <<-YAML
    provision:
      - mode: system
        script: |
          #!/bin/sh
          set -eu
          apk add --no-cache curl ca-certificates
          curl -sfL https://get.k0s.sh -o /tmp/k0s-install.sh
          sh /tmp/k0s-install.sh
          if ! rc-service k0scontroller status >/dev/null 2>&1; then
            k0s install controller --single
          fi
          rc-service k0scontroller start
    probes:
      - description: "k0s to be running"
        script: |
          #!/bin/sh
          if ! timeout 30 sh -c "until test -f /var/lib/k0s/pki/admin.conf; do sleep 3; done"; then
            echo >&2 "k0s kubeconfig file has not yet been created"
            exit 1
          fi
        hint: |
          The k0s control plane is not ready yet.
          Inspect the VM with "limactl shell <name>" to debug.
    networks:
      - lima: tf-lima-network-1
    additionalDisks:
      - name: tf-lima-disk-3
    copyToHost:
      - guest: "/var/lib/k0s/pki/admin.conf"
        host: "{{.Dir}}/copied-from-guest/kubeconfig.yaml"
        deleteOnStop: true
    message: |
      To run kubectl on the host (assumes kubectl is installed), run the following commands:
      --------
      export KUBECONFIG="{{.Dir}}/copied-from-guest/kubeconfig.yaml"
      kubectl ...
      --------
  YAML

  depends_on = [
    lima_network.network_1,
    lima_disk.instance_3_disk,
  ]
}

# ---------------------------------------------------------------------------
# Instância 4: Alpine puro na network 1
# ---------------------------------------------------------------------------

resource "lima_instance" "instance_4" {
  name     = "tf-lima-instance-4"
  template = "template:alpine"
  cpus     = 2
  memory   = "4GiB"
  disk     = "20GiB"

  config = <<-YAML
    networks:
      - lima: tf-lima-network-1
  YAML

  depends_on = [
    lima_network.network_1,
  ]
}
