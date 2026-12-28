#!/usr/bin/env bash
# 確認正式環境可用（make infra-check）：SSM 連得到 EC2、Docker 裝好了、EC2 連得到 RDS。
# 在 CloudShell 執行；指令透過 SSM Run Command 在 EC2 上跑。
set -euo pipefail
cd "$(dirname "$0")"

region=$(terraform output -raw region)
instance_id=$(terraform output -raw instance_id)
db_address=$(terraform output -raw db_address)
db_name=$(terraform output -raw db_name)
db_username=$(terraform output -raw db_username)
db_password_parameter=$(terraform output -raw db_password_parameter)

export AWS_REGION=$region AWS_PAGER=

echo "→ 等待 $instance_id 連上 SSM"
for _ in {1..30}; do
  status=$(aws ssm describe-instance-information \
    --filters "Key=InstanceIds,Values=$instance_id" \
    --query 'InstanceInformationList[0].PingStatus' --output text)
  [[ $status == Online ]] && break
  sleep 10
done
[[ $status == Online ]] || { echo "✗ 5 分鐘內沒有連上 SSM（狀態：$status）" >&2; exit 1; }

# 密碼由 EC2 自己從 SSM 讀取，不會出現在這裡，也不會留在 Run Command 的紀錄。
remote=$(cat <<EOF
#!/bin/bash
set -euo pipefail
# 結束碼 2 代表完成但有警告，不算失敗。
cloud-init status --wait > /dev/null || [[ \$? -eq 2 ]] || { tail -20 /var/log/cloud-init-output.log; exit 1; }
docker --version
docker compose version
PGPASSWORD=\$(aws ssm get-parameter --region $region --name $db_password_parameter --with-decryption --query Parameter.Value --output text)
export PGPASSWORD
docker run --rm -e PGPASSWORD public.ecr.aws/docker/library/postgres:18-alpine \\
  psql "host=$db_address dbname=$db_name user=$db_username sslmode=require connect_timeout=10" -Atc 'select version()'
EOF
)

echo "→ 在 EC2 上檢查 Docker 與資料庫連線"
command_id=$(aws ssm send-command \
  --instance-ids "$instance_id" \
  --document-name AWS-RunShellScript \
  --parameters "$(jq -n --arg script "$remote" '{commands: [$script], executionTimeout: ["300"]}')" \
  --query Command.CommandId --output text)

for _ in {1..60}; do
  sleep 5
  status=$(aws ssm get-command-invocation --command-id "$command_id" --instance-id "$instance_id" \
    --query Status --output text 2>/dev/null || echo Pending)
  case $status in Pending | InProgress | Delayed) ;; *) break ;; esac
done

aws ssm get-command-invocation --command-id "$command_id" --instance-id "$instance_id" \
  --query StandardOutputContent --output text
if [[ $status != Success ]]; then
  aws ssm get-command-invocation --command-id "$command_id" --instance-id "$instance_id" \
    --query StandardErrorContent --output text >&2
  echo "✗ 檢查失敗（$status）" >&2
  exit 1
fi
echo "✅ 正式環境可用"
