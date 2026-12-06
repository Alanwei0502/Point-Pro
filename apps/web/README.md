# apps/web

Point Pro 的前端：Next.js（App Router）+ TypeScript，UI 用 Tailwind CSS + shadcn/ui，語系有英文與繁體中文。

> 目前是空目錄，由 [S0-3](https://github.com/Alanwei0502/Point-Pro/issues/23) 建立 Next.js 專案骨架。

## 會服務的網址

| 網址 | 對象 |
|---|---|
| `{brand}.pointpro.xxx/{location}/...` | 顧客：菜單、訂位、點餐 |
| `app.pointpro.xxx/{brand}/{location}/...` | 成員：後台與門市營運 |
| `pointpro.xxx` | 產品首頁 |

API 型別由 `../api/openapi.yaml` 產生，不手寫（見 [ADR-0003](../../docs/adr/0003-spec-first-openapi.md)）。
