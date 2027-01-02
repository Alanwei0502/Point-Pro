#!/usr/bin/env bash
# 在 QA 建立示範品牌「ABC熱炒」（make infra-seed）。在 CloudShell 執行。
# 用法：seed.sh <email>，這個人會成為示範品牌的管理者，要先在 QA 的後台註冊。
#
# 只支援 QA：示範資料的 PIN 是公開的。prod 沒有 ALLOW_SEED 這個設定，程式也會拒絕執行。
set -euo pipefail
cd "$(dirname "$0")"

email=$1
export AWS_REGION=ap-east-2 AWS_PAGER=

instance_id=$(terraform -chdir=../envs/qa/app output -raw instance_id)
user_pool_id=$(terraform -chdir=../envs/qa/persistent output -raw user_pool_id)
subject=$(aws cognito-idp admin-get-user --user-pool-id "$user_pool_id" --username "$email" \
  --query "UserAttributes[?Name=='sub'].Value | [0]" --output text)
# 這個值會放進主機執行的指令，先確認格式。
[[ $subject =~ ^[0-9a-f-]{36}$ ]] || { echo "✗ 找不到 $email 的帳號" >&2; exit 1; }

# 用和 API 相同的版本，資料表的結構才會一致。
./run.sh "$instance_id" <<SCRIPT
#!/bin/bash
set -euo pipefail
cd /opt/takotable
image=\$(docker inspect --format '{{.Config.Image}}' takotable-api-1)
aws ecr get-login-password --region $AWS_REGION | docker login --username AWS --password-stdin "\${image%%/*}"
docker run --rm --env-file api.env --env SEED_ADMIN_SUBJECT=$subject "\${image/takotable\/api:/takotable/seed:}"
SCRIPT
