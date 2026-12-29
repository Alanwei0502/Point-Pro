#!/usr/bin/env bash
# 確認一個環境可用（make infra-check）：SSM 連得到 EC2、Docker 裝好了、EC2 連得到 RDS。
# 在 CloudShell 執行；指令透過 SSM Run Command 在 EC2 上跑。
# 用法：check.sh <qa|prod>
set -euo pipefail
cd "$(dirname "$0")"

environment=$1
# CloudShell 開在東京，要指定資源所在的 region。
export AWS_REGION=ap-east-2 AWS_PAGER=

instance_id=$(terraform -chdir="../envs/$environment/app" output -raw instance_id)
db=$(terraform -chdir="../envs/$environment/app" output -json db)
field() { jq -r ".$1" <<< "$db"; }

echo "→ 等待 $instance_id 連上 SSM"
for _ in {1..30}; do
  status=$(aws ssm describe-instance-information \
    --filters "Key=InstanceIds,Values=$instance_id" \
    --query 'InstanceInformationList[0].PingStatus' --output text)
  [[ $status == Online ]] && break
  sleep 10
done
[[ $status == Online ]] || { echo "✗ 5 分鐘內沒有連上 SSM（狀態：$status）" >&2; exit 1; }

echo "→ 在 EC2 上檢查 Docker 與資料庫連線"
# 密碼由 EC2 自己從 SSM 讀取，不會出現在這裡，也不會留在 Run Command 的紀錄。
./run.sh "$instance_id" <<SCRIPT
#!/bin/bash
set -euo pipefail
# 結束碼 2 代表完成但有警告，不算失敗。
cloud-init status --wait > /dev/null || [[ \$? -eq 2 ]] || { tail -20 /var/log/cloud-init-output.log; exit 1; }
docker --version
docker compose version
PGPASSWORD=\$(aws ssm get-parameter --region $AWS_REGION --name $(field password_parameter) --with-decryption --query Parameter.Value --output text)
export PGPASSWORD
docker run --rm -e PGPASSWORD public.ecr.aws/docker/library/postgres:18-alpine \\
  psql "host=$(field address) dbname=$(field name) user=$(field username) sslmode=require connect_timeout=10" -Atc 'select version()'
SCRIPT
echo "✅ $environment 可用"
