#!/usr/bin/env bash
# 把指定版本部署到一個環境。由 .github/actions/deploy 執行。
# 用法：AWS_REGION=... deploy.sh <qa|prod> <instance id> <registry> <git commit>
set -euo pipefail
cd "$(dirname "$0")"

environment=$1 instance_id=$2 registry=$3 tag=$4

# host/ 只有三個小檔案，壓縮後直接放進指令，不用另外找地方存放。
files=$(tar -C host -cz . | base64 | tr -d '\n')

./run.sh "$instance_id" <<SCRIPT
#!/bin/bash
set -euo pipefail
cloud-init status --wait > /dev/null || [[ \$? -eq 2 ]]
mkdir -p /opt/point-pro
echo '$files' | base64 -d | tar -xz -C /opt/point-pro
bash /opt/point-pro/up.sh '$environment' '$AWS_REGION' '$registry' '$tag'
SCRIPT
