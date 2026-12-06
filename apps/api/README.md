# apps/api

Point Pro 的後端 API：Go + [Gin](https://gin-gonic.com/)，API 契約以 [`openapi.yaml`](./openapi.yaml) 為準（spec-first，見 [ADR-0003](../../docs/adr/0003-spec-first-openapi.md)）。

## 常用指令（在 repo 根目錄執行）

| 指令 | 用途 |
|---|---|
| `make run-api` | 在本機執行 API，`curl localhost:8080/healthz` 確認 |
| `make test-api` | 執行測試 |
| `make gen-api` | 改完 `openapi.yaml` 後重新產生 `internal/apigen/apigen.gen.go` |

用 Docker 執行（正式環境同一份映像檔）：

```bash
docker build -t point-pro-api apps/api
docker run --rm -p 8080:8080 point-pro-api
```

## 設定（環境變數）

| 變數 | 預設值 | 說明 |
|---|---|---|
| `APP_ENV` | `development`（Docker 映像檔內為 `production`） | `production` 時輸出 JSON log、Gin 用 release 模式 |
| `PORT` | `8080` | HTTP 監聽的 port |
| `LOG_LEVEL` | `info` | `debug`、`info`、`warn`、`error` |

設定不合法時程式會直接啟動失敗並說明原因，不會帶著錯誤的設定跑起來。

## 結構

依領域分 package，package 內部再分層（見 [ADR-0002](../../docs/adr/0002-package-by-domain-with-ports-at-edges.md)）：

```
apps/api/
├── openapi.yaml            # API 契約（唯一的真實來源）
├── oapi-codegen.yaml       # 程式碼產生設定
├── cmd/api/                # main：讀設定、組裝依賴、啟動與優雅關閉 HTTP server
└── internal/
    ├── apigen/             # 由 openapi.yaml 產生的介面與型別（*.gen.go 不要手改）
    ├── httpserver/         # 把各領域的 handler 組成 Gin router
    ├── health/             # 領域 package 範例：/healthz
    └── platform/           # 跨領域的基礎設施
        ├── config/         #   環境變數設定
        └── logging/        #   slog 與請求 log middleware
```

### 新增一支 API 的流程

1. 在 `openapi.yaml` 加上路徑與 schema。
2. `make gen-api`：`apigen.StrictServerInterface` 會多一個方法，**此時編譯會失敗**，提醒你還沒實作。
3. 在對應的領域 package 實作那個方法；新的領域 package 要嵌入 `internal/httpserver/router.go` 的 `handlers`。
4. 寫測試，`make test-api`。

之後會加入：`db/migrations/`（goose）與 `db/queries/`（sqlc），以及 `menu`、`reservation` 等領域 package。
