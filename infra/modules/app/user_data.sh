#!/bin/bash
# EC2 第一次開機時由 cloud-init 以 root 執行一次。log 在主機的 /var/log/cloud-init-output.log。
set -euxo pipefail

dnf install -y docker

# Amazon Linux 沒有 Docker Compose 的套件，從官方 release 下載並核對檢查碼。
# 升級時兩個值要一起改：https://github.com/docker/compose/releases
COMPOSE_VERSION=v5.8.1
COMPOSE_SHA256=e169103deb35aa6633a78eca0a2a0658275d573dd689a33c839c71badfa00cce
PLUGIN_DIR=/usr/local/lib/docker/cli-plugins

mkdir -p "$PLUGIN_DIR"
curl -fsSL --retry 5 --retry-all-errors -o /tmp/docker-compose \
  "https://github.com/docker/compose/releases/download/${COMPOSE_VERSION}/docker-compose-linux-aarch64"
echo "${COMPOSE_SHA256}  /tmp/docker-compose" | sha256sum -c -
install -m 0755 /tmp/docker-compose "$PLUGIN_DIR/docker-compose"
rm /tmp/docker-compose

systemctl enable --now docker
