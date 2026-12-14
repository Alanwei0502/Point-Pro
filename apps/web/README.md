# apps/web

Point Pro 的前端：Next.js 16（App Router）+ TypeScript，UI 用 Tailwind CSS + shadcn/ui，語系有繁體中文與英文。

## 會服務的網址

| 網址 | 對象 |
|---|---|
| `{brand}.pointpro.xxx/{location}/...` | 顧客：菜單、訂位、點餐 |
| `app.pointpro.xxx/{brand}/{location}/...` | 成員：後台與門市營運 |
| `pointpro.xxx` | 產品首頁 |

## 指令

需要 Node.js 26（見 `.nvmrc`）與 pnpm。

在 **`apps/web/`** 目錄下：

```bash
nvm use            # 切換到 .nvmrc 指定的 Node.js 版本（有用 nvm 的話）
pnpm install       # 安裝依賴
pnpm dev           # 開發伺服器 http://localhost:3000
pnpm test          # Vitest
pnpm lint          # ESLint
pnpm typecheck     # 產生路由型別後執行 tsc
pnpm gen:api       # 由 ../api/openapi.yaml 產生 src/lib/api/schema.d.ts
pnpm build         # 正式建置，輸出 .next/standalone
pnpm start         # 執行建置好的 standalone server.js（與 Docker 映像檔相同的啟動方式）
```

在 **repo 根目錄**下（`make` 與 Docker 都以根目錄為準）：

```bash
make run-api       # 首頁會呼叫 Go API 的 /healthz，要另外啟動
make run-web       # 等同 apps/web 的 pnpm dev
make test-web      # 等同 apps/web 的 pnpm test
make gen           # 重新產生 Go 與前端的 API 程式碼

docker build -t point-pro-web apps/web
docker run --rm -p 3000:3000 -e API_URL=http://host.docker.internal:8080 point-pro-web
```

## 環境變數

| 變數 | 預設 | 說明 |
|---|---|---|
| `API_URL` | `http://localhost:8080` | Go API 的位址，只在伺服器端使用 |
| `PORT` | `3000` | 監聽的 port（Docker 映像檔） |

## 結構

```
messages/            # 介面文字：zh-TW.json、en.json，兩邊的 key 必須一致（有測試檢查）
src/
  proxy.ts           # 每個請求先經過這裡：決定語系並改寫到 /[locale]/...
  i18n/              # next-intl 設定：支援的語系、載入訊息檔、語系感知的 Link 與 router
  app/[locale]/      # 所有頁面；[locale] 由 proxy 在內部補上，網址上看不到
  components/        # 共用元件；ui/ 是 shadcn/ui 產生的元件
  lib/api/           # 呼叫 Go API：schema.d.ts（產生的，勿手改）、client、各 API 的包裝
```

## 幾個設計決定

- **API 型別不手寫**：改 API 先改 `../api/openapi.yaml`，再執行 `make gen`（[ADR-0003](../../docs/adr/0003-spec-first-openapi.md)）。
- **瀏覽器不直接打 Go API**：由 Next.js 在伺服器端呼叫（`src/lib/api/client.ts` 標記了 `server-only`），之後登入也是同樣的 BFF 架構（[ADR-0005](../../docs/adr/0005-staff-auth-via-cognito.md)）。
- **`/api/*` 屬於 Go API**：`make dev` 與正式環境都由 Caddy 把 `/api/*` 直接轉給 Go，Next.js 收不到。Next.js 自己的 Route Handler（例如登入的 callback）請放在 `/auth/...` 這類路徑，不要放在 `app/api/`。
- **語系不放在網址**：用 next-intl 的 `localePrefix: "never"`，語系存在 `NEXT_LOCALE` cookie，第一次造訪依瀏覽器語言決定，預設繁體中文。
- **Cache Components**：頁面的靜態部分在建置時預先產生，每次請求才知道的資料（例如 API 狀態）包在 `<Suspense>` 裡串流補上。

## 給 AI agent

`AGENTS.md` 由 `next dev` 自動產生與維護，提醒 agent 先讀 `node_modules/next/dist/docs/` 裡對應版本的文件。
