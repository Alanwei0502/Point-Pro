# 以 Go + Next.js 在同一個 repo 內整個重寫，不做漸進替換

原系統（Express + Prisma 後端、Vite + React 前端）沒有正式營運、也沒有要保留的資料，而這次重構的首要目的是學習並做成作品集，所以決定前後端整個重寫成 Go API（`apps/api`）與 Next.js（`apps/web`），並在同一個 repo 改為 monorepo（含 `infra/`），以保留 git 歷史、Issues 與分支保護。舊的 `point-pro-be/`、`point-pro-fe/` 只當參考，新版功能齊全後刪除；資料庫 schema 重新設計，不做資料遷移。

## Considered Options

- **Strangler fig（用 proxy 讓 Go 逐支接手舊 API）**：前後端同時換掉、又多一層 proxy，在沒有線上使用者的情況下成本大於學習價值。
- **開新 repo**：會失去 git 歷史與既有的 GitHub 設定。
