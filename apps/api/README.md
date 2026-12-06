# apps/api

Point Pro 的後端 API：Go + [Gin](https://gin-gonic.com/)，API 契約以 [`openapi.yaml`](./openapi.yaml) 為準（spec-first，見 [ADR-0003](../../docs/adr/0003-spec-first-openapi.md)）。

> 目前是空目錄，由 [S0-2](https://github.com/Alanwei0502/Point-Pro/issues/22) 建立 Go 專案骨架。

## 預計結構

依領域分 package，package 內部再分層（見 [ADR-0002](../../docs/adr/0002-package-by-domain-with-ports-at-edges.md)）：

```
apps/api/
├── openapi.yaml          # API 契約（唯一的真實來源）
├── cmd/api/              # main：組裝依賴、啟動 HTTP server
├── internal/
│   ├── menu/             # 一個領域一個 package
│   ├── reservation/      #   handler.go / service.go / store.go
│   ├── ordering/
│   ├── payment/          # 對外部金流用 port 介面
│   └── platform/         # 跨領域的基礎設施：設定、log、資料庫連線、驗證
├── db/
│   ├── migrations/       # goose 的 SQL migration
│   └── queries/          # sqlc 的 SQL 查詢
└── Dockerfile
```
