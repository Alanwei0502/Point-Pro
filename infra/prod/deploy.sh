#!/usr/bin/env bash
# 把指定版本部署到正式環境。由 .github/workflows/deploy.yml 執行。
# 用法：AWS_REGION=... deploy.sh <instance id> <registry> <git commit>
set -euo pipefail
cd "$(dirname "$0")"

instance_id=$1 registry=$2 tag=$3

# app/ 只有三個小檔案，壓縮後直接放進指令，不用另外找地方存放。
files=$(tar -C app -cz . | base64 | tr -d '\n')

./run.sh "$instance_id" <<EOF
#!/bin/bash
set -euo pipefail
cloud-init status --wait > /dev/null || [[ \$? -eq 2 ]]
mkdir -p /opt/point-pro
echo '$files' | base64 -d | tar -xz -C /opt/point-pro
bash /opt/point-pro/up.sh '$AWS_REGION' '$registry' '$tag'
EOF
