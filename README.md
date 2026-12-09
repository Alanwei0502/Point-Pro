# Point Pro

提供給多個餐飲品牌使用的訂位與點餐 SaaS：顧客線上訂位、入座後掃碼點餐，各門市的成員在後台接單、管理訂位與菜單並結帳。

這個專案正在從 Express + Vite 重寫成 **Go + Next.js + PostgreSQL，部署在 AWS**，同時也是軟體工程的學習專案。進度見 [Roadmap issue](https://github.com/Alanwei0502/Point-Pro/issues/8) 與 [`docs/roadmap.md`](docs/roadmap.md)。

## 目錄

| 目錄 | 內容 |
|---|---|
| [`apps/api/`](apps/api/) | 後端 API：Go + Gin，契約在 `openapi.yaml` |
| [`apps/web/`](apps/web/) | 前端：Next.js（App Router）+ TypeScript |
| [`infra/`](infra/) | AWS 基礎設施：Terraform |
| [`docs/`](docs/) | Roadmap、架構決策紀錄（`docs/adr/`）、給 AI agent 的說明（`docs/agents/`） |
| [`GLOSSARY.md`](GLOSSARY.md) | 領域名詞：程式碼、issue、PR 都用這裡的用語 |
| `point-pro-be/`、`point-pro-fe/` | **舊版**（Express + Vite），只當參考，新版功能對等後刪除 |

## 開發

所有常用操作都透過根目錄的 `Makefile`：

```bash
make help
```

| 指令 | 用途 | 狀態 |
|---|---|---|
| `make dev` | 啟動本機開發環境（PostgreSQL、API、Web、Caddy） | 待 [S0-4](https://github.com/Alanwei0502/Point-Pro/issues/24) |
| `make test` | 執行所有測試（Go 與 Web） | ✅ |
| `make run-api` | 在本機執行 Go API（http://localhost:8080） | ✅ |
| `make run-web` | 在本機執行 Next.js（http://localhost:3000） | ✅ |
| `make gen` | 由 `openapi.yaml` 與 SQL 重新產生程式碼 | Go 與前端型別已完成；sqlc 待 S0-4 |
| `make migrate` | 對本機資料庫執行 migration | 待 S0-4 |

### 需要的工具

隨著切片 0 的進度補上確切版本：

- Docker（含 Docker Compose）
- Go 1.27 以上（macOS：`brew install go`）
- Node.js 26 以上（見 `apps/web/.nvmrc`）與 pnpm 10
- Terraform、AWS CLI（只有動到 `infra/` 時需要）

## 怎麼參與

1. 從 [Roadmap issue](https://github.com/Alanwei0502/Point-Pro/issues/8) 找沒有被擋住的 issue。
2. 從 `main` 開分支，一個 issue 一個 PR；`main` 受分支保護，必須透過 PR 合併。
3. 命名用 [`GLOSSARY.md`](GLOSSARY.md) 的用語；重要的架構決定寫成 [`docs/adr/`](docs/adr/) 裡的 ADR。
