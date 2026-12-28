# Point Pro 重寫 Roadmap

把 Point Pro 從 Express + Vite 重寫成 **Go + Next.js + PostgreSQL、部署在 AWS 的多品牌 SaaS**，同時當作軟體工程的學習專案與作品集。名詞以 [`GLOSSARY.md`](../GLOSSARY.md) 為準，架構決策見 [`docs/adr/`](./adr/)。

## 進行方式

- **垂直切片**：每個切片都從資料庫、API、畫面一路打通，**在本機可以完整操作、CI 通過就算完成**。
- **先做業務功能，部署延後**（2026-12 調整）：先依序完成切片 1 到 6，有從訂位到結帳的完整流程可以展示時，再回來做切片 0 剩下的 S0-8（網域、CloudFront）與 S0-9（自動部署）。在那之前不買網域，正式環境需要時才用 Terraform 建立、驗證完就拆掉（見 [ADR-0007 的 2026-12 修訂](./adr/0007-ec2-compose-and-rds-deployment.md)）。代價是只有在正式環境才會出現的問題會比較晚發現。
- **切片開工前先質問**：每個切片開始時做一輪簡短的質問，把這個切片的細節定下來，寫回 GLOSSARY 與 ADR，再開始寫程式。下方各切片列的「開工時要決定」就是這一輪的起點。
- **一個切片一個（或數個）PR**，`main` 受分支保護，CI 綠燈才能合併。
- **舊程式碼**（`point-pro-be/`、`point-pro-fe/`）只當參考，新版功能對等後刪除（見切片 8）。

## 每個切片都要符合（共通的完成定義）

- API 先改 `openapi.yaml`，Go 介面與前端型別由程式產生，CI 檢查產生的程式碼沒有落差。
- 領域邏輯有單元測試；有碰資料庫的功能有整合測試（testcontainers 跑真的 PostgreSQL）。
- 每張業務資料表都有 `brand_id`、RLS 規則，以及以 `brand_id` 開頭的索引；有一個測試證明「A 品牌讀不到 B 品牌的資料」。
- 介面文字放在訊息檔，**英文與繁體中文**兩個語系都要有。
- 敏感操作寫入稽核紀錄。
- 在本機用 `make dev` 實際操作過；有畫面的功能在 PR 說明裡附上截圖或錄影。

## 切片總覽

| # | 切片 | 主要學習主題 |
|---|---|---|
| 0 | Walking skeleton | Monorepo、Docker、GitHub Actions、Terraform、AWS 網路與 IAM |
| 1 | 註冊、品牌與門市、成員 | Cognito / OIDC、多租戶、RLS、授權模型、稽核紀錄 |
| 2 | 菜單管理 | 領域建模、`sqlc` + `goose`、S3 presigned 上傳、OpenAPI 型別產生 |
| 3 | 訂位 | TDD（時段計算、桌位分配）、時區、SES、個資匿名化排程 |
| 4 | 入座與點餐 | 來客生命週期、QR token、門市裝置綁定與 PIN（自建驗證）、價格快照 |
| 5 | 訂單管理 | 狀態機、部分取消、樂觀鎖 |
| 6 | 現金結帳 | 帳單計算、主管授權、交易一致性 |
| 7 | 即時推播 | SSE、事件設計、CloudFront 長連線 |
| 8 | LINE Pay | Hexagonal port / adapter、外部金流、冪等性、密鑰加密；完成後移除舊程式碼 |
| 9 | 可觀測性 | 結構化 log、metrics、tracing、告警 |
| 10 | 產品首頁 | Next.js 靜態產生、SEO |
| 11 | 訂閱收費 | Stripe Billing、webhook、方案限制 |

---

## 切片 0：Walking skeleton

**目標**：一個什麼業務功能都沒有、但「從程式碼到 AWS 正式環境」整條路都打通的骨架。

- Monorepo：`apps/api`（Go + Gin）、`apps/web`（Next.js）、`infra/`（Terraform）、根目錄 `Makefile`
- Go：`openapi.yaml` 定義 `GET /healthz`，`oapi-codegen` 產生 Gin strict server
- Next.js：App Router、Tailwind + shadcn/ui、`next-intl`（en / zh-TW），首頁用 `openapi-fetch` 呼叫 `/healthz`
- 本機：Docker Compose 跑 PostgreSQL、API、Web、Caddy；`goose` 與 `sqlc` 設定就位
- CI：Go 與 Web 的 lint、型別檢查、測試、程式碼產生落差檢查、Docker build
- AWS：帳號安全設定、Budgets 警示、Terraform state（S3）、GitHub Actions OIDC role
- Terraform：VPC、EC2（只用 SSM、不開 SSH）、RDS、ECR、Route 53、ACM 萬用憑證、CloudFront
- CD：推 ECR → 透過 SSM 部署 → 跑 migration → 正式環境 `/healthz` smoke test；正式環境沒有在執行時略過部署
- `make infra-up` / `make infra-down`：一行建立或拆掉按小時計費的正式環境

**完成的定義**：正式環境建立後，push 到 `main` 時 `https://app.pointpro.xxx` 自動更新，畫面顯示 API 健康狀態，並可切換中英文；`make infra-down` 之後不再有按小時計費的資源。

## 切片 1：註冊、品牌與門市、成員

**目標**：品牌老闆自助註冊開店、建立門市、邀請成員；平台管理者能停用品牌。

- Cognito user pool（Terraform）、Next.js BFF 登入流程、Go 驗證 JWT
- 品牌、門市、成員資料模型；RLS；管理者、店長兩種後台角色與門市指派
- 管理者強制 TOTP MFA
- 後台網址 `app.pointpro.xxx/{brand}/{location}/...` 與門市切換
- 稽核紀錄基礎（先記錄成員角色變更）
- 平台管理者：品牌列表、停用品牌（顧客頁暫停、後台唯讀）

**開工時的決定**（2026-12）：

- **網址代稱**：3–30 個字，只能用小寫英文、數字與連字號，連字號不能在開頭、結尾或連續出現。品牌的代稱會變成子網域，所以保留 `app`、`api`、`www` 等名稱不給品牌使用。
- **邀請連結**：7 天內有效，只能使用一次。
- **最後一位管理者**：不能被移除或降級，要先指定另一位管理者。

**拆成的步驟**：

| 步驟 | 內容 |
|---|---|
| S1-1 | 品牌、門市、成員的資料表與 RLS，用測試證明品牌之間互相隔離 |
| S1-2 | 登入：Cognito user pool、Next.js BFF、Go 驗證 JWT |
| S1-3 | 註冊後建立品牌與第一家門市 |
| S1-4 | 後台畫面、門市管理與切換 |
| S1-5 | 邀請成員、角色權限、管理者 MFA、稽核紀錄 |
| S1-6 | 平台管理者停用品牌（移到切片 6 之後做） |

## 切片 2：菜單管理

**目標**：管理者維護品牌菜單，各門市設定供應狀態，顧客能在品牌子網域看到門市菜單。

- 分類、餐點、選項群組（最少與最多可選數）、選項
- 圖片以 S3 presigned URL 直接上傳，經 CloudFront 提供
- 門市供應狀態（供應中、售完、不供應）
- 顧客菜單頁 `{brand}.pointpro.xxx/{location}/menu`（Next.js 子網域 middleware）

**開工時的決定**（2026-12）：

- **菜單文字只存一份**：餐點名稱與說明由品牌自己輸入，需要雙語時寫在同一個欄位（例如「鮭魚壽司 Salmon」）。介面文字仍然有中英文兩個語系。
- **圖片**：JPEG、PNG、WebP，5 MB 以內；瀏覽器直接上傳到 S3，不另外產生縮圖。
- **排序**：管理者手動調整分類與餐點的順序，所有門市共用。
- **選項群組屬於單一餐點**，不在餐點之間共用。儲存時整組取代，但沿用原有選項的 ID，只改價格時顧客購物車裡的選項仍然有效。
- **刪除餐點是真的刪除**：訂單存的是下單當時的品名與價格，不受影響。

## 切片 3：訂位

**目標**：顧客線上訂位，店長在後台管理訂位。

- 營業規則（門市時區）→ 即時計算可訂時段
- 桌位管理；訂位分配一張或多張桌位（TDD）
- SES 寄訂位確認信
- 個資匿名化排程（訂位結束滿 12 個月）

**開工時要決定**：顧客能否從確認信自行取消、逾時多久沒到算 no-show、可提前多久訂位、同一時段的人數上限。

## 切片 4：入座與點餐

**目標**：來客入座、掃描專屬 QR code 點餐；店員在門市裝置上操作。

- 來客（由訂位轉成或現場客）、佔用桌位、專屬 QR token
- 門市裝置綁定、員工編號 + PIN（argon2id、鎖定機制）
- 顧客點餐：訂單、訂單品項價格快照、選項規則驗證
- 外帶訂單

**開工時要決定**：QR code 的出示方式（螢幕或列印）、顧客點餐是否需要店員確認、裝置憑證的有效期限。

## 切片 5：訂單管理

**目標**：門市即時掌握訂單並標記上菜、取消未上菜品項。

- 訂單與訂單品項狀態、已上菜數量
- 取消未上菜品項（稽核紀錄）
- 併發修改的處理（樂觀鎖）

## 切片 6：現金結帳

**目標**：來客以現金結帳並離席。

- 帳單（內用以來客為單位、外帶以訂單為單位）
- 離席；未付款離開與作廢帳單需要主管授權
- 稽核紀錄記下操作者與核准者

## 切片 7：即時推播

**目標**：後台畫面即時看到新訂位、新訂單、供應狀態變更。

- Go SSE endpoint（依門市分頻道）、15 秒 heartbeat、斷線重連
- 前端收到事件後讓 TanStack Query 重新抓取

## 切片 8：LINE Pay

**目標**：顧客以 LINE Pay 付款，款項進入門市自己的商家帳戶。

- `payment` port 介面 + LINE Pay adapter（sandbox）
- 門市的 LINE Pay 憑證加密存放（金鑰在 SSM）
- 付款確認的冪等性與失敗處理
- **完成後**：新版功能已涵蓋舊系統，刪除 `point-pro-be/`、`point-pro-fe/`

## 切片 9：可觀測性

- 結構化 log（`slog`）、metrics、分散式 tracing（OpenTelemetry）、錯誤告警

## 切片 10：產品首頁

- `pointpro.xxx` 產品介紹頁（靜態產生、SEO、中英文）

## 切片 11：訂閱收費

- 方案與限制、Stripe Billing、webhook 處理
