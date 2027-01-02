#!/usr/bin/env bash
# 在主機上執行：把這個環境更新到指定的版本。由 ../deploy.sh 透過 SSM 送過來執行。
# 用法：up.sh <qa|prod> <region> <registry> <git commit>
set -euo pipefail
cd "$(dirname "$0")"

region=$2
export ENVIRONMENT=$1 REGISTRY=$3 IMAGE_TAG=$4

# 讀出 /takotable/<環境>/<名稱>/ 底下的所有設定，寫成 <名稱>.env（只有 root 能讀）。
umask 077
for name in api web migrate; do
  aws ssm get-parameters-by-path --region "$region" --path "/takotable/$ENVIRONMENT/$name" --with-decryption \
    --query 'Parameters[].[Name, Value]' --output text |
    sed -E 's|^.*/([A-Z0-9_]+)\t|\1=|' > "$name.env"
  [[ -s $name.env ]] || { echo "✗ SSM 沒有 /takotable/$ENVIRONMENT/$name 的設定" >&2; exit 1; }
done

aws ecr get-login-password --region "$region" | docker login --username AWS --password-stdin "$REGISTRY"
docker compose pull --quiet

# 先更新資料庫再換程式：migration 只做新增之類舊程式也能接受的改動，切換的幾秒內才不會出錯。
echo "→ 套用 migration"
docker run --rm --env-file migrate.env --entrypoint /migrate "$REGISTRY/takotable/api:$IMAGE_TAG" up

echo "→ 啟動 $IMAGE_TAG"
docker compose up --detach --remove-orphans

# 經過 Caddy 檢查，確認整條路都通。
for path in /api/readyz /; do
  if ! curl --fail --silent --show-error --output /dev/null \
    --retry 30 --retry-delay 2 --retry-all-errors --max-time 10 "http://localhost$path"; then
    echo "✗ $path 沒有正常回應" >&2
    docker compose ps --all >&2
    exit 1
  fi
done

# 清掉不再使用的舊映像檔，避免磁碟慢慢被塞滿。
docker image prune --all --force > /dev/null
echo "✅ $ENVIRONMENT 已更新到 $IMAGE_TAG"
