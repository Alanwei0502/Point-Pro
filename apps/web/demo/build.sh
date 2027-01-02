#!/usr/bin/env bash
# 產生公開示範網站（apps/web/out/demo），由 make demo 執行。說明見 README.md。
set -euo pipefail
cd "$(dirname "$0")/.."

base=/takotable/demo
work=$(mktemp -d)
db="takotable-demo-$$"
trap 'kill $(jobs -p) 2>/dev/null || true; docker rm --force "$db" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT

(cd ../api && CGO_ENABLED=0 go build -o "$work/" ./cmd/demo ./cmd/migrate)

# 用完就丟的資料庫，不會碰到開發環境的。沒有指定 port，由 Docker 挑一個空的。
docker run --detach --rm --name "$db" --publish 127.0.0.1::5432 --tmpfs /var/lib/postgresql \
  --env POSTGRES_USER=takotable --env POSTGRES_PASSWORD=takotable --env POSTGRES_DB=takotable \
  postgres:18-alpine -c fsync=off -c synchronous_commit=off >/dev/null
address=$(docker port "$db" 5432/tcp)
until docker exec "$db" pg_isready --quiet --host 127.0.0.1 --username takotable; do sleep 0.5; done

export TIME_ZONE APP_DATABASE_PASSWORD=takotable_app
TIME_ZONE=$("$work/demo" zone)
export MIGRATE_DATABASE_URL="postgres://takotable:takotable@$address/takotable?sslmode=disable"
export DATABASE_URL="postgres://takotable_app:takotable_app@$address/takotable?sslmode=disable"
"$work/migrate" up

# 網頁與資料互不相干，同時進行。
export DEMO_BASE_PATH=$base DEMO_MANIFEST="$work/manifest.json" DEMO_PHOTOS="${WITH_PHOTOS:+$work/photos}"
DEMO_PHOTO_CACHE="$PWD/demo/.photos" IMAGE_BASE_URL="$base/photos" HOST=127.0.0.1 PORT=8390 "$work/demo" &
api=$!
NOINDEX=true pnpm build
until [ -f "$DEMO_MANIFEST" ]; do
  kill -0 $api 2>/dev/null || { echo "建立示範資料失敗" >&2; exit 1; }
  sleep 1
done

API_URL=http://127.0.0.1:8390 NOINDEX=true node demo/export.ts
