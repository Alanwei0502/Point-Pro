# apps/api

Point Pro 的後端 API：Go + [Gin](https://gin-gonic.com/)，API 契約以 [`openapi.yaml`](./openapi.yaml) 為準（spec-first，見 [ADR-0003](../../docs/adr/0003-spec-first-openapi.md)）。

## 常用指令（在 repo 根目錄執行）

| 指令 | 用途 |
|---|---|
| `make dev` | 用 Docker Compose 啟動 API（air 熱重載）、資料庫與前端，`curl localhost/api/healthz` 確認 |
| `make run-api` | 不透過 Docker，直接在本機執行 API（要自己設定下面的必填環境變數） |
| `make test-api` | 執行測試；整合測試會用 Docker 啟動 PostgreSQL，Docker 要先執行（`go test -short ./...` 只跑不需要 Docker 的） |
| `make gen-api` | 改完 `openapi.yaml` 後重新產生 `internal/apigen/apigen.gen.go` |
| `make gen-sql` | 改完 `db/queries/` 或 migration 後重新產生 `internal/dbgen/`（sqlc） |
| `make migrate` | 在 api 容器裡對本機資料庫套用 migration（要先 `make dev`） |
| `make migrate-new name=...` | 在 `db/migrations/` 新增一個 migration 檔 |

用 Docker 執行（正式環境同一份映像檔）：

```bash
docker build -t point-pro-api apps/api
docker run --rm -p 8080:8080 -e DATABASE_URL=... -e OIDC_ISSUER=... -e OIDC_CLIENT_ID=... point-pro-api
```

## 設定（環境變數）

| 變數 | 預設值 | 說明 |
|---|---|---|
| `APP_ENV` | `development`（Docker 映像檔內為 `production`） | `production` 時輸出 JSON log、Gin 用 release 模式 |
| `PORT` | `8080` | HTTP 監聽的 port |
| `LOG_LEVEL` | `info` | `debug`、`info`、`warn`、`error` |
| `DATABASE_URL` | 必填 | 以 `pointpro_app` 角色連線；用資料表擁有者連線的話 RLS 不會生效 |
| `OIDC_ISSUER` | 必填 | 登入服務的網址，本機是 `devidp`，正式環境是 Cognito |
| `OIDC_CLIENT_ID` | 必填 | 只接受發給這個 client 的 access token |

設定不合法時程式會直接啟動失敗並說明原因，不會帶著錯誤的設定跑起來。

`cmd/migrate` 用資料表擁有者的帳號，讀 `MIGRATE_DATABASE_URL`；有設定 `APP_DATABASE_PASSWORD` 時，套用完會讓 `pointpro_app` 可以用這個密碼登入。`make migrate` 在 api 容器裡執行，用的是 `docker-compose.yml` 裡的值，不會受到你 shell 裡的環境變數影響。

## 結構

依領域分 package，package 內部再分層（見 [ADR-0002](../../docs/adr/0002-package-by-domain-with-ports-at-edges.md)）：

```
apps/api/
├── openapi.yaml            # API 契約（唯一的真實來源）
├── oapi-codegen.yaml       # 程式碼產生設定
├── sqlc.yaml               # sqlc 設定：schema 讀 db/migrations，查詢讀 db/queries
├── .air.toml               # make dev 裡的熱重載設定
├── cmd/
│   ├── api/                # main：讀設定、組裝依賴、啟動與優雅關閉 HTTP server
│   ├── devidp/             # 本機的登入服務，代替 Cognito
│   └── migrate/            # 執行 goose migration（migration 檔 embed 在執行檔裡）
├── db/
│   ├── migrations/         # goose 的 SQL migration，檔名是 00001_xxx.sql 這種流水號
│   └── queries/            # sqlc 的查詢，依領域分檔
└── internal/
    ├── apigen/             # 由 openapi.yaml 產生的介面與型別（*.gen.go 不要手改）
    ├── dbgen/              # 由 db/ 的 SQL 產生的查詢程式碼（sqlc 產生，不要手改）
    ├── httpserver/         # 把各領域的 handler 組成 Gin router，並依 openapi.yaml 驗證請求與登入
    ├── devidp/             # 本機登入服務的實作，測試也用它發 token
    ├── account/            # /me：登入的人屬於哪些品牌
    ├── health/             # 領域 package 範例：/healthz、/readyz
    └── platform/           # 跨領域的基礎設施
        ├── apierr/         #   回給前端的錯誤
        ├── auth/           #   驗證 access token
        ├── config/         #   環境變數設定
        ├── database/       #   InBrand：限定在一個品牌內讀寫資料；dbtest/ 是整合測試用的資料庫
        └── logging/        #   slog 與請求 log middleware
```

### 新增一支 API 的流程

1. 在 `openapi.yaml` 加上路徑與 schema。
2. `make gen-api`：`apigen.StrictServerInterface` 會多一個方法，**此時編譯會失敗**，提醒你還沒實作。
3. 在對應的領域 package 實作那個方法；新的領域 package 要嵌入 `internal/httpserver/router.go` 的 `handlers`。
4. 寫測試，`make test-api`。

### 改資料表與查詢的流程

1. `make migrate-new name=add_menu_items`，在新檔的 `-- +goose Up` 與 `-- +goose Down` 寫 SQL。
2. `make migrate` 套用到本機資料庫。
3. 在 `db/queries/<領域>.sql` 寫查詢，`-- name: 函式名稱 :one|:many|:exec` 開頭（見 [ADR-0004](../../docs/adr/0004-sqlc-instead-of-orm.md)）。
4. `make gen-sql`，`internal/dbgen` 會多出對應的 Go 函式與型別。

新的業務資料表要照 [`00002_brands_locations_members.sql`](./db/migrations/00002_brands_locations_members.sql) 開頭的四點來寫（`brand_id`、複合外鍵、RLS、授權），並加進 [`brand_test.go`](./internal/platform/database/brand_test.go) 的 `businessTables`；漏掉時測試會失敗。

### 品牌隔離

讀寫業務資料都要透過 `database.InBrand`，交易裡只看得到該品牌的資料（見 [ADR-0008](../../docs/adr/0008-multi-tenant-brand-with-rls.md)）：

```go
err := database.InBrand(ctx, pool, brandID, func(tx pgx.Tx) error {
	// 用 tx 查詢，不要用 pool
})
```

本機的 `pointpro` 帳號是 superuser，會略過 RLS，不能用來驗證隔離是否有效；整合測試用的是 API 實際使用的 `pointpro_app`。

之後會加入 `menu`、`reservation` 等領域 package。
