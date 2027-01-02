# 章魚小二 Takotable

提供給多個餐飲品牌使用的訂位與點餐 SaaS：顧客線上訂位、入座後掃碼點餐，各門市的成員在後台接單、管理訂位與菜單並結帳。

以 **Go + Next.js + PostgreSQL** 開發、部署在 AWS，由舊版（Express + Vite）整個重寫而來。**[看產品首頁](https://alanwei0502.github.io/takotable/)，或[逛逛示範餐廳](https://alanwei0502.github.io/takotable/demo/)**。進度見 [Roadmap issue](https://github.com/Alanwei0502/takotable/issues/8) 與 [`docs/roadmap.md`](docs/roadmap.md)。

## 目錄

| 目錄 | 內容 |
|---|---|
| [`apps/api/`](apps/api/) | 後端 API：Go + Gin，契約在 `openapi.yaml` |
| [`apps/web/`](apps/web/) | 前端：Next.js（App Router）+ TypeScript |
| [`infra/`](infra/) | AWS 基礎設施：Terraform |
| [`docs/architecture.md`](docs/architecture.md) | **架構導覽**：AWS、資料庫、前後端與學習順序，想了解這個專案先讀這份 |
| [`docs/outage.md`](docs/outage.md) | 店裡斷網時給店員的應變流程，可以印出來 |
| [`docs/legal/`](docs/legal/) | 隱私權政策與服務條款的初稿，還沒有生效 |
| [`docs/`](docs/) | Roadmap、架構決策紀錄（`docs/adr/`）、給 AI agent 的說明（`docs/agents/`） |
| [`GLOSSARY.md`](GLOSSARY.md) | 領域名詞：程式碼、issue、PR 都用這裡的用語 |

## 開發

所有常用操作都透過根目錄的 `Makefile`：

```bash
make help
```

| 指令 | 用途 |
|---|---|
| `make dev` | 用 Docker Compose 啟動本機開發環境並跑 migration，瀏覽 http://localhost |
| `make preview` | 網站改用正式版本，速度和正式環境相同。`make dev` 因為每一頁都要當場編譯，會慢很多；改程式後要重新執行，回到開發模式用 `make dev` |
| `make showcase` | 把產品首頁輸出成靜態檔；`main` 的網站有變動時，GitHub Actions 會用它發布到 GitHub Pages。登入按鈕預設到「即將開放」頁，設定 repository variable `SHOWCASE_APP_URL` 才會連到後台（見 [infra/README.md](infra/README.md)） |
| `make demo` | 產生公開示範：把ABC熱炒的每一頁存成靜態檔，和產品首頁一起發布（見 [apps/web/demo/README.md](apps/web/demo/README.md)）。檢查用 `make test-demo` |
| `make seed` | 在本機建立示範品牌「ABC熱炒」：菜單與照片、桌位與座位圖、一週的訂位、帳號 |
| `make down` / `make logs` | 停止開發環境（資料會保留）／持續顯示 log |
| `make observe` | 額外啟動 Grafana（系統健康的儀表板，http://localhost:3001）、Jaeger（trace，http://localhost:16686）與 Prometheus（指標與告警，http://localhost:9091） |
| `make test` | 執行所有測試（Go 與 Web） |
| `make test-e2e` | 用真的 Chrome 走完點餐到結帳、顧客線上訂位（要先 `make dev`） |
| `make lint` | 執行所有靜態檢查：golangci-lint（用 Docker）、ESLint、`tsc --noEmit`、`terraform fmt` / `validate` |
| `make gen` | 由 `openapi.yaml` 與 SQL 重新產生程式碼（oapi-codegen、sqlc、openapi-typescript） |
| `make check-gen` | 確認 commit 裡產生的程式碼沒有過期（要在沒有未提交改動時跑） |
| `make migrate` | 對本機資料庫套用 migration（在 api 容器裡執行；`make dev` 會自動執行） |
| `make migrate-new name=...` | 新增一個 migration 檔 |
| `make run-api` / `make run-web` | 不透過 Docker，直接在本機執行 Go API（:8080）或 Next.js（:3000） |
| `make infra-up` / `infra-check` / `infra-seed` / `infra-down` | 建立、檢查 AWS 上的 QA，放入示範資料，用完拆掉；在 CloudShell 執行，建立後按小時計費（見 [`infra/README.md`](infra/README.md)） |

### 本機開發環境（`make dev`）

```
瀏覽器 → http://localhost（Caddy）─┬─ /api/* → Go API（air 熱重載）
                                   └─ 其他   → Next.js（next dev 熱更新）
make migrate（在 api 容器裡）→ PostgreSQL 18（本機用 localhost:5432 連，帳號、密碼、資料庫都是 takotable）
       → http://localhost:8090 本機的登入服務（代替 Cognito，輸入任何 email 就能登入）
       → http://localhost:8091 模擬的 LINE Pay、http://localhost:8092 模擬的 Stripe（都不會真的付款）
       → http://localhost:9090 本機的模擬 S3（存放餐點圖片）
       → http://localhost:8025 本機的收信匣（API 寄出的信都在這裡）
```

**第一次使用**，資料庫是空的，先建立示範品牌：

```bash
make seed
```

1. 開 http://app.localhost，按「以ABC熱炒的管理者登入」，可以看菜單、訂位與各種設定。
2. 現場操作（入座、點餐、出餐、結帳）在門市裝置上：到「中山旗艦店 → 店員與裝置」按「綁定這台裝置」，再開 http://app.localhost/pos，用 `make seed` 最後印出的員工編號與 PIN 登入。
3. 顧客頁面是 http://abc.localhost/zhongshan/menu 與 http://abc.localhost/zhongshan/book 。

重複執行 `make seed` 不會覆蓋改過的資料，只會補上缺少的照片，並在接下來一週都沒有訂位時補上訂位。照片從 imgur 下載，需要網路。

- 三種網址：產品首頁 http://localhost、後台 http://app.localhost、各品牌的顧客頁面 `http://{品牌}.localhost`。Chrome 與 Firefox 會自動把 `*.localhost` 指向本機，不用改 hosts 檔。
- 原始碼直接掛進容器，**存檔就會自動重新載入**，不需要重新執行 `make dev`。改了 `go.mod` 或 `package.json` 的依賴時，重新執行 `make dev` 即可。
- 第一次啟動要下載依賴，約需幾分鐘；之後約 20 秒。
- 資料庫的資料存在 Docker volume，`make down` 不會清掉；要整個重來用 `docker compose down -v`。
- 需要本機的 80 與 5432 port 沒有被占用。兩個 port 都只開給本機（127.0.0.1），同一個區網的其他電腦連不到。
- api 與 web 容器用你的 uid 執行，在 Linux 上寫進原始碼目錄的檔案也會是你的。請透過 `make` 啟動；直接執行 `docker compose` 時 uid 預設是 1000。目前只在 macOS（OrbStack）上實際測過。

### CI（GitHub Actions）

每個 PR 與推到 `main` 的 commit 都會跑 [`.github/workflows/ci.yml`](.github/workflows/ci.yml)：

| 檢查 | 內容 | 本機對應的指令 |
|---|---|---|
| `api (lint, test)` | golangci-lint、`go test -race` | `make lint-api test-api` |
| `web (lint, typecheck, test)` | ESLint、`tsc --noEmit`、Vitest | `make lint-web test-web` |
| `codegen (no drift)` | 重新產生程式碼後不能有差異 | `make check-gen` |
| `infra (fmt, validate, test)` | Terraform 格式與語法、QA 與 prod 互相隔離（不連 AWS） | `make lint-infra` |
| `image (api)`、`image (web)`、`image (seed)` | 在 arm64 上建置部署用的 Docker image（不推送） | — |
| `e2e` | 啟動整套環境，用 Chrome 走完點餐到結帳、顧客線上訂位 | `make preview` 後 `make test-e2e` |
| `ci-ok` | 上面全部通過才會通過；`main` 的必要檢查只設這一個 | — |

推 PR 前先跑 `make lint test`，大部分問題在本機就能抓到。新功能與修 bug 都先寫會失敗的測試，流程見 [`docs/agents/testing.md`](docs/agents/testing.md)。

### 需要的工具

隨著切片 0 的進度補上確切版本：

- Docker（含 Docker Compose）：`make dev` 與 `make gen` 的 sqlc 都用 Docker 執行
- Go 1.27 以上（macOS：`brew install go`）
- Node.js 26 以上（見 `apps/web/.nvmrc`）與 pnpm 10
- Terraform 1.13 以上（`make lint` 會檢查 `infra/` 的格式與語法，不連 AWS；實際操作 AWS 在 CloudShell 進行，見 [`infra/bootstrap/README.md`](infra/bootstrap/README.md)）

## 怎麼參與

1. 從 [Roadmap issue](https://github.com/Alanwei0502/takotable/issues/8) 找沒有被擋住的 issue。
2. 從 `main` 開分支，一個 issue 一個 PR；`main` 受分支保護，必須透過 PR 合併。
3. 命名用 [`GLOSSARY.md`](GLOSSARY.md) 的用語；重要的架構決定寫成 [`docs/adr/`](docs/adr/) 裡的 ADR。
