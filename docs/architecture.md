# 章魚小二架構導覽

這份文件從外到內說明整個系統：AWS、資料庫、後端、前端，最後用幾個真實流程把它們串起來。目的是讓你讀完之後，知道每一段程式在哪裡、為什麼這樣設計，而不只是知道用了什麼技術。

- 名詞的定義在 [`GLOSSARY.md`](../GLOSSARY.md)，例如「來客」和「訂位」的差別。
- 每個重大決定的理由與替代方案在 [`docs/adr/`](./adr/)。這裡只講結論，並附上對應的 ADR。
- 指令與本機環境的說明在 [`README.md`](../README.md)，AWS 的操作步驟在 [`infra/README.md`](../infra/README.md)。

內容在 2026-12-29 逐段和程式碼核對過。之後兩邊不一致時，以程式碼為準。

**目錄**

1. [先看全貌](#1-先看全貌)
2. [AWS 架構](#2-aws-架構)
3. [資料庫](#3-資料庫)
4. [後端（Go）](#4-後端go)
5. [前端（Next.js）](#5-前端nextjs)
6. [跟著五個流程走一遍](#6-跟著五個流程走一遍)
7. [開發、測試與部署](#7-開發測試與部署)
8. [還沒完成與還沒驗證的部分](#8-還沒完成與還沒驗證的部分)
9. [建議的學習順序與練習](#9-建議的學習順序與練習)

---

## 1. 先看全貌

章魚小二是給餐飲品牌用的 SaaS。一個品牌可以有多家門市，顧客線上訂位、入座後掃碼點餐、用手機付款，門市在平板上接單與結帳。

```mermaid
flowchart LR
    guest["顧客的手機<br/>sushi-go.網域"] --> web
    staff["門市平板、後台<br/>app.網域"] --> web
    visitor["訪客<br/>網域"] --> web
    subgraph server["伺服器"]
        web["Next.js<br/>apps/web"] -->|HTTP + JSON| api["Go API<br/>apps/api"]
    end
    api --> db[(PostgreSQL)]
    api --> ext["LINE Pay、Stripe<br/>SES 寄信、S3 圖片"]
    web -->|登入| cognito["Cognito"]
```

三個最重要的觀念，後面會一直出現：

| 觀念 | 意思 | 為什麼 |
|---|---|---|
| **瀏覽器不直接呼叫 Go API** | 畫面由 Next.js 產生，資料由 Next.js 在伺服器端向 Go 拿。這種做法叫 BFF（Backend for Frontend） | 登入憑證只存在伺服器與 httpOnly cookie，網頁上的 JavaScript 拿不到 |
| **每一筆資料都屬於某個品牌** | 資料表都有 `brand_id`，由資料庫本身保證看不到別的品牌 | 就算程式漏寫 `WHERE brand_id = ...`，也不會外洩 |
| **契約先行** | 先改 [`openapi.yaml`](../apps/api/openapi.yaml)，再由工具產生 Go 介面與 TypeScript 型別 | 前後端對不起來時，編譯就會失敗，不用等到執行 |

### 網址決定看到什麼

整個前端是**同一個** Next.js 程式，依網域決定顯示哪一組頁面（[`lib/hosts.ts`](../apps/web/src/lib/hosts.ts)）：

| 網址 | 給誰 | 本機 |
|---|---|---|
| `網域/`、`網域/en` | 產品首頁 | `http://localhost` |
| `app.網域/` | 後台（帳號登入） | `http://app.localhost` |
| `app.網域/pos` | 門市裝置（綁定裝置 + PIN） | `http://app.localhost/pos` |
| `app.網域/platform` | 平台管理者 | `http://app.localhost/platform` |
| `{品牌}.網域/` | 顧客：選擇門市 | `http://sushi-go.localhost` |
| `{品牌}.網域/{門市}/menu`、`/{門市}/book` | 看菜單、線上訂位 | |
| `{品牌}.網域/o/{token}` | 掃碼點餐 | |
| `{品牌}.網域/r/{token}` | 查看或取消訂位 | |
| `{品牌}.網域/pay/{token}` | LINE Pay 付款結果 | |

### 用了哪些技術

| 部分 | 技術 | 為什麼 |
|---|---|---|
| 後端 | Go、Gin、oapi-codegen | 契約先行，Gin 只負責路由（[ADR-0003](./adr/0003-spec-first-openapi.md)） |
| 資料庫 | PostgreSQL 18、sqlc、goose | 直接寫 SQL，由工具產生有型別的函式（[ADR-0004](./adr/0004-sqlc-instead-of-orm.md)） |
| 前端 | Next.js 16、React 19、Tailwind CSS、shadcn/ui、next-intl | 畫面主要在伺服器產生 |
| 即時更新 | SSE 加上 PostgreSQL 的 `LISTEN` / `NOTIFY` | 只需要單向通知，不用另外架 Redis |
| 測試 | Go testing、testcontainers、Vitest、Playwright | 整合測試用真的 PostgreSQL |
| 部署 | Docker Compose、Terraform、GitHub Actions、AWS | 單台主機，成本可控（[ADR-0007](./adr/0007-ec2-compose-and-rds-deployment.md)） |

### Repo 的結構

```text
apps/api/        Go 後端
apps/web/        Next.js 前端
infra/           Terraform 與部署用的檔案
docs/            roadmap、ADR 與這份文件
docker-compose.yml   本機環境（make dev）
Makefile             所有常用指令
```

---

## 2. AWS 架構

> 相關決定：[ADR-0007](./adr/0007-ec2-compose-and-rds-deployment.md)。QA 與 prod 的架構相同，下面畫的是其中一個。目前 AWS 上**沒有**任何環境在執行，原因見[第 8 節](#8-還沒完成與還沒驗證的部分)。

### 2.1 一個請求怎麼走

```mermaid
flowchart TB
    browser["瀏覽器"]
    browser -->|"1. 查網域"| r53["Route 53<br/>DNS"]
    browser -->|"2. HTTPS"| cf["CloudFront<br/>CDN 與 HTTPS 憑證（ACM）"]
    browser -->|"圖片 cdn.網域"| cf2["CloudFront（圖片）"] --> s3[("S3<br/>圖片")]

    subgraph vpc["VPC 10.0.0.0/16（台北 ap-east-2）"]
        subgraph pub["公有子網路"]
            ec2["EC2 t4g.small<br/>Caddy → Next.js / Go API<br/>（Docker Compose）"]
        end
        subgraph priv["私有子網路 × 2"]
            rds[("RDS PostgreSQL 18<br/>db.t4g.micro")]
        end
    end

    cf -->|"3. VPC origin，只有 port 80"| ec2
    ec2 -->|"4. 只有 EC2 能連 5432"| rds
    ec2 --> ssm["SSM<br/>設定、密鑰、遠端指令"]
    ec2 --> cw["CloudWatch<br/>log 與告警"]
    ec2 --> ses["SES 寄信"]
    ec2 -.->|"拉映像檔"| ecr["ECR"]
```

一步一步看：

1. **Route 53** 把網域翻譯成 CloudFront 的位址。
2. **CloudFront** 是 AWS 分布在各地的節點，負責 HTTPS，並快取 JS、CSS 這類檔名帶雜湊的檔案。頁面與 API 一律不快取，因為內容依登入者與品牌而不同。
3. CloudFront 用 **VPC origin** 從 VPC 內部連到主機。主機不對網際網路開任何 port，掃描 IP 的攻擊連不到它。
4. 主機上的 **Caddy** 依路徑分流：`/api/*` 給 Go，其他給 Next.js。`/api` 主要留給 LINE Pay、Stripe 這種一定要直接呼叫 Go 的外部服務。
5. **RDS** 在私有子網路，路由表沒有通往網際網路的路，安全群組也只接受 EC2。

### 2.2 每個服務在做什麼

| 服務 | 用途 | 設定檔 |
|---|---|---|
| VPC、子網路、安全群組 | 隔離的私有網路，以及每台機器的防火牆 | [`modules/app/network.tf`](../infra/modules/app/network.tf) |
| EC2 | 跑三個容器：Caddy、Next.js、Go API | [`modules/app/compute.tf`](../infra/modules/app/compute.tf) |
| RDS | 代管的 PostgreSQL | [`modules/app/database.tf`](../infra/modules/app/database.tf) |
| CloudFront | 網站的入口 | [`modules/app/cdn.tf`](../infra/modules/app/cdn.tf) |
| CloudWatch、SNS | 收 log；錯誤太多、健康檢查一直沒有成功或硬碟快滿時寄信 | [`modules/app/monitoring.tf`](../infra/modules/app/monitoring.tf) |
| SSM Parameter Store | 環境變數與密鑰 | [`modules/app/settings.tf`](../infra/modules/app/settings.tf)、[`modules/persistent/settings.tf`](../infra/modules/persistent/settings.tf) |
| SSM Session Manager、Run Command | 不開 SSH 就能管理主機與部署 | [`deploy/run.sh`](../infra/deploy/run.sh) |
| Route 53、ACM | 網域、HTTPS 憑證 | [`modules/persistent/domain.tf`](../infra/modules/persistent/domain.tf) |
| SES | 寄信 | [`shared/mail.tf`](../infra/shared/mail.tf) |
| Cognito | 後台帳號的註冊、登入與兩步驟驗證 | [`modules/persistent/cognito.tf`](../infra/modules/persistent/cognito.tf) |
| S3 + CloudFront | 餐點圖片 | [`modules/persistent/images.tf`](../infra/modules/persistent/images.tf) |
| ECR | 存放 Docker 映像檔 | [`shared/ecr.tf`](../infra/shared/ecr.tf) |
| IAM | 每個角色能做什麼 | 分散在各檔案 |
| Budgets | 花費超過 US$10 / 20 / 30 時寄信 | [`bootstrap/budgets.tf`](../infra/bootstrap/budgets.tf) |

### 2.3 為什麼 Terraform 分成這些目錄

先依**環境**分，再依**生命週期**分。每個目錄有自己的 state（Terraform 記錄「我建過什麼」的檔案），刪除一個不會影響其他的。

| 目錄 | 什麼時候建 | 為什麼分開 |
|---|---|---|
| `bootstrap/` | 一次 | 存放 state 的 bucket 必須先存在，其他目錄的 state 才有地方放 |
| `shared/` | 一次，常駐 | 映像檔與寄信網域，兩個環境共用 |
| `envs/{qa,prod}/persistent/` | 每個環境一次，常駐 | 幾乎免費，但重建很麻煩：刪掉 Cognito，所有人的帳號就沒了 |
| `envs/qa/app/` | 測試時建，用完就拆 | EC2 與 RDS 按小時計費，整組每小時約 US$0.05 |
| `envs/prod/app/` | 有餐廳使用時建，之後常駐 | 有真實的顧客資料，開啟備份與刪除保護 |

`envs/` 底下幾乎只有「用哪個網域、要不要備份」這類差異，實際的內容都在 [`modules/`](../infra/modules)，兩個環境才會一直保持相同。兩個環境的差別見 [`infra/README.md`](../infra/README.md#qa-與-prod)。

### 2.4 權限與密鑰

這裡沒有任何長期的 AWS 密鑰，全部用臨時憑證：

- **GitHub Actions 部署**：GitHub 發一個 JWT 證明「我是這個 repo 的 main 分支」，AWS 驗證後給一小時的憑證（OIDC）。分成三個 role：一個只能推映像檔與找出主機，另外兩個各自只能對 QA 或 prod 的主機執行指令，prod 的還要先有人核准（[`github_oidc.tf`](../infra/bootstrap/github_oidc.tf)、[`deploy_role.tf`](../infra/modules/persistent/deploy_role.tf)）。
- **主機上的程式**：EC2 掛著一個 IAM role，AWS SDK 會自動拿到臨時憑證。它只能上傳與刪除圖片、寄信、寫 log、拉映像檔、讀 SSM 裡**自己環境**的設定，以及讓 SSM 管理這台主機。AWS 內建的 SSM 政策可以讀整個帳號的參數，所以另外用 Deny 擋掉，QA 的主機才讀不到 prod 的密碼。
- **密碼**：由 Terraform 產生後直接寫進 SSM，用 write-only 參數，所以 state 裡也看不到。例外是 Cognito 的 client secret，它本來就是 state 裡的屬性。

環境變數的流向：

```text
Terraform ──寫入──► SSM  /takotable/{qa 或 prod}/api/DATABASE_URL
                         /takotable/{qa 或 prod}/web/APP_URL ...
部署時主機 ──讀出整個路徑──► api.env、web.env ──► 容器的環境變數
```

程式只認環境變數，不知道 SSM 的存在（[`config.go`](../apps/api/internal/platform/config/config.go)），所以本機用 Docker Compose 提供同樣的變數就能執行。

---

## 3. 資料庫

> 相關決定：[ADR-0004](./adr/0004-sqlc-instead-of-orm.md)（不用 ORM）、[ADR-0006](./adr/0006-separate-reservation-and-visit.md)（訂位與來客分開）、[ADR-0008](./adr/0008-multi-tenant-brand-with-rls.md)（多租戶）。
> 資料表定義在 [`db/migrations/`](../apps/api/db/migrations)，查詢在 [`db/queries/`](../apps/api/db/queries)。

### 3.1 資料表的關係

共 27 張業務資料表。除了 `brands` 本身，每一張都有 `brand_id` 指向它，圖上省略不畫。

**品牌、門市與成員**

```mermaid
erDiagram
    brands ||--o{ locations : "有"
    brands ||--o{ members : "有"
    brands ||--o| subscriptions : "訂閱"
    brands ||--o{ audit_logs : "操作紀錄"
    members ||--o{ member_locations : "被指派"
    locations ||--o{ member_locations : ""
    brands ||--o{ invitations : "發出"
    invitations ||--o{ invitation_locations : "加入後指派"
    locations ||--o{ invitation_locations : ""
    locations ||--o{ devices : "綁定"
    members |o--o{ devices : "目前操作的人"
```

**菜單**

```mermaid
erDiagram
    menu_categories ||--o{ menu_items : "分類"
    menu_items ||--o{ option_groups : "例如辣度"
    option_groups ||--o{ options : "例如小辣"
    menu_items ||--o{ set_groups : "套餐的分組"
    set_groups ||--o{ set_choices : "可以選的餐點"
    menu_items ||--o{ set_choices : ""
    menu_items ||--o{ location_menu_items : "各門市供應狀態"
    locations ||--o{ location_menu_items : ""
    brands ||--o{ option_group_presets : "常用選項的範本"
```

**訂位、入座、點餐與結帳**

```mermaid
erDiagram
    locations ||--o{ opening_hours : "營業時間"
    locations ||--o{ dining_tables : "桌位"
    locations ||--o{ floor_fixtures : "座位圖的固定設施"
    dining_tables ||--o{ table_holds : "被佔用的時段"
    reservations |o--o{ table_holds : "預先保留"
    visits |o--o{ table_holds : "正在使用"
    reservations |o--o| visits : "入座後成為"
    locations ||--o{ waitlist_entries : "候位"
    waitlist_entries |o--o| visits : "入座後成為"
    visits ||--o{ visit_tokens : "點餐 QR code"
    visits |o--o{ orders : "內用"
    orders ||--|{ order_items : "品項"
    visits |o--o{ bills : "內用結帳"
    visits ||--o{ bill_shares : "拆帳"
    bill_shares ||--o{ bill_share_items : "依品項拆時"
    bill_shares |o--o{ bills : "每一份結帳"
    orders |o--o{ bills : "外帶結帳"
    locations ||--o{ line_pay_accounts : "收款設定"
    line_pay_accounts ||--o{ line_payments : "收款帳戶"
    line_payments |o--o| bills : "付清後成立"
    online_takeouts ||--o{ line_payments : "先付款"
    online_takeouts |o--o| orders : "付清後成立"
```

### 3.2 每張表存什麼

| 資料表 | 內容與值得注意的欄位 |
|---|---|
| `brands` | 品牌。`slug` 是網址代稱，全平台唯一；`suspended_at` 有值代表被停用 |
| `locations` | 門市，也存營業規則：`timezone`、`slot_minutes`（時段間隔）、`dining_minutes`（用餐時間）、`booking_days`（最遠可訂幾天後）。`last_order_number` 是取號機；`floor_columns`、`floor_rows` 是座位圖的大小（格）；`ordering_paused_until` 之前顧客不能自己送單，過了就恢復，不用清掉；`pickup_board_enabled` 是要不要使用外帶叫號；`staff_calls_enabled` 是能不能用手機呼叫店員；`takeout_enabled`、`takeout_lead_minutes`、`takeout_per_time` 是線上外帶的設定；`guest_waitlist_open` 是客人能不能掃碼自己候位，取餐時間由營業時間推導，不存進資料庫 |
| `members` | 某人在某品牌的身分與角色。管理者、店長有 `cognito_sub`（登入帳號），店員沒有；`pin_hash`、`pin_failures`、`pin_locked_until` 用在門市裝置 |
| `member_locations` | 成員可以進入哪些門市 |
| `login_removals` | 離開品牌的人，以及什麼時候刪除他的登入帳號（4.8）。登入帳號不屬於任何品牌，所以沒有 `brand_id`；API 不能直接讀寫，只能經過函式 |
| `invitations`、`invitation_locations` | 邀請連結與加入後指派的門市 |
| `devices` | 綁定的平板，以及目前輸入 PIN 的人（`operator_id`、`operator_expires_at`）。`reported_at` 與 `watching` 是最後一次回報，用來判斷店裡有沒有斷網；`kitchen_seen_at` 是最後一次看著「廚房」的時間（都見 5.7）。`offline_register` 是斷網時用來收銀的那一台，每家門市最多一台；`practiced_at` 是上次在那一台練習的時間 |
| `offline_records` | 離線收銀補傳上來的每一筆（[ADR-0009](adr/0009-offline-register-event-log.md)）。`id` 由裝置產生，也是成立的來客、訂單或帳單的 `id`，重送時靠它認出來；`issue` 是對不上的原因，`resolved_at` 是主管標示處理好了的時間，其他欄位寫入後不能改。餐點內容與稱呼只在訂單上，不在這裡 |
| `menu_categories`、`menu_items`、`option_groups`、`options` | 品牌共用的菜單 |
| `set_groups`、`set_choices` | 套餐的分組與可以選的餐點。有分組的 `menu_items` 就是套餐；外鍵讓還在套餐裡的餐點不能刪除 |
| `option_group_presets` | 常用選項群組的範本，套用時複製到餐點上，所以和 `option_groups` 之間沒有外鍵 |
| `location_menu_items` | 某門市的某道菜是售完還是不供應。沒有紀錄就是供應中 |
| `opening_hours` | 每週幾的幾點到幾點營業。可訂的時段由它計算，不存進資料庫 |
| `dining_tables` | 桌位。`archived_at` 是軟刪除，歷史紀錄才不會斷。`plan_x`、`plan_y`、`plan_width`、`plan_height` 是在座位圖上的位置，使用中的桌位一定有。新增、修改與移除都在儲存座位圖時一次完成 |
| `floor_fixtures` | 座位圖上的櫃檯、門口等固定設施，只用來認方向。每次儲存座位圖都整批換新 |
| `reservations` | 訂位。`token_hash` 對應確認信的連結，也用來認出重送（見 4.4）；`anonymized_at` 是清除個資的時間；`guest_phone_key` 是電話數字的最後九碼，用來認出同一位顧客 |
| `table_holds` | **哪張桌子在哪段時間被佔用**，訂位與來客共用。`ends_at` 由 `period` 自動算出，讓查詢能用索引跳過歷史資料 |
| `visits` | 一組正在用餐的客人。`left_at` 有值代表已離席 |
| `visit_tokens` | 點餐 QR code 的雜湊值 |
| `waitlist_entries` | 候位的客人。`closed_at` 是空的代表還在等；結束時一起清空稱呼與電話，由 `CHECK` 保證。入座的記下 `visit_id`。`phone_key` 和 `reservations.guest_phone_key` 相同，用來擋下同一支電話重複登記。超過 12 小時的當作已經結束，`number` 也以這段時間取號，所以不用每天歸零 |
| `staff_calls` | 客人用手機呼叫店員。`answered_at` 是空的代表還在等，部分唯一索引讓同一桌同一種只有一筆；結帳與離席時一起填上 |
| `orders` | 一次送出的點餐。`request_id` 防止重複送出；`unpaid_takeout` 標出還沒結帳的外帶，由結帳與作廢帳單的 SQL 一起更新；`awaiting_pickup` 標出還沒有人來拿的外帶：線上外帶都有，店員點的要門市使用外帶叫號才有，成立時就決定 |
| `order_items` | 品項。`name`、`options`、`unit_price`、`station_id` 是**下單當下的快照**；`version` 用於樂觀鎖。套餐是一列（`is_set`），裡面的每一道各是一列（`set_item_id` 指向套餐）：金額只在套餐那一列，出餐區與上菜在每一道；套餐的 `served_quantity` 是每一道的最小值，所以「還有沒有沒上完的」不用分開判斷 |
| `bills` | 結清的帳單。作廢是填 `voided_at`，不刪除。`paid_at` 是在系統上結帳的時間，`sold_at` 決定算在哪一天的實收，`received_at` 是補登時填的實際收款時間；`service_charge` 是 `total` 裡的服務費，`discount` 是已經扣掉的折扣；`method` 是 `other` 時，`method_name` 是自訂付款方式當時的名稱 |
| `bill_shares`、`bill_share_items` | 拆帳的每一份，以及依品項拆時包含哪些餐點（均分的沒有）。金額在拆的時候就算好；取消或重新拆是填 `removed_at`，作廢過的帳單還會參照。結帳後 `bills.share_id` 指向它 |
| `discounts` | 店長設定的折扣，`percent` 或 `amount` 剛好填一個。套用時把內容複製到 `visits` 或 `orders` 的 `discount_*`，`removed_at` 有值代表不能再選 |
| `custom_payment_methods` | 門市自訂的付款方式，例如街口支付。結帳時把名稱複製到 `bills.method_name`，`removed_at` 有值代表不能再選 |
| `stations` | 品牌的出餐區。`menu_categories.station_id` 是分類屬於哪一區，空的是不分區 |
| `station_printers` | 每家門市的每個出餐區由哪一台印廚房單，沒有資料就不印 |
| `printers` | 門市的出單機。憑證只存雜湊；`substitute_id` 是代印的那一台；`polled_at` 超過 2 分鐘就是離線 |
| `print_jobs` | 列印工作。`printer_id` 是原本要印的那一台，代印時不改。`content` 是要印的文字，不是圖片，印完就清掉；只開錢櫃的沒有 `content`。`visit_id` 只有點餐 QR code 有，離席後還沒印的就不印；`content` 裡有完整的點餐網址，所以印完一定要清掉 |
| `cash_counts` | 錢櫃的現金清點，只新增。`since` 到 `counted_at` 是算進來的時間；應有的金額是 `opening`（上次留下的）加 `received`（收的減退的現金）；`replaced_at` 有值代表數錯重來。結帳、作廢與清點都先鎖門市再記時間，每筆現金才會剛好算到一次 |
| `line_pay_accounts` | 門市的 LINE Pay 帳戶，`channel_secret` 加密後才存。更換帳戶時舊的填 `removed_at` 保留，之前的付款才退得了款 |
| `line_payments` | 每一次 LINE Pay 付款的狀態。對象是來客、外帶訂單或還沒成立的線上外帶，剛好一個 |
| `online_takeouts` | 顧客在網站上點的外帶。付清之後才建立 `orders`，所以廚房、帳單與營業額的查詢不用排除還沒付款的。`request` 是顧客點的內容，扣款前用它再檢查一次；`quote` 是算好價格的內容，扣款後照它成立。`phone_key` 和 `reservations.guest_phone_key` 相同，用來找出同一位顧客。`start_at` 是廚房開始做的時間，`printed_at` 之前還沒印廚房單。`cancelled_at` 之後帳單作廢並退款，不能再收錢 |
| `subscriptions` | 品牌的方案，內容以 Stripe 為準 |
| `audit_logs` | 誰在什麼時候做了什麼。API 的角色只有新增與查詢的權限，改不了也刪不掉。取消線上外帶的原因可能寫到顧客，滿 12 個月由 `anonymize_online_takeouts()` 清空，顧客要求刪除個資時由 `erase_cancel_reasons()` 提早清空，其他內容不動 |

**狀態欄位有哪些值**（PostgreSQL 的 enum，填別的值會被資料庫拒絕）：

| 欄位 | 值 |
|---|---|
| `reservations.status` | `confirmed` 等待中、`seated` 已入座、`cancelled` 已取消、`no_show` 未到 |
| `line_payments.status` | `pending`、`confirming`、`paid`、`failed`、`refunding`、`refunded`（轉換見 6.3） |
| `bills.method` | `cash`、`card`、`line_pay`、`other`（自訂付款方式） |
| `staff_calls.kind` | `help` 需要服務、`checkout` 要結帳 |
| `location_menu_items.availability` | `available` 供應中、`sold_out` 售完、`hidden` 不供應 |
| `members.role` | `admin` 管理者、`manager` 店長、`staff` 店員 |
| `subscriptions.plan` | `free`、`pro` |

**訂單沒有狀態欄位**：進度由每個品項的「已上幾份、取消幾份」算出來，不會出現狀態和內容互相矛盾。所以系統也不知道一道餐點是「製作中」還是「還沒開始」。

### 3.3 最重要的設計：RLS 隔離品牌

RLS（Row-Level Security）是 PostgreSQL 的功能，讓資料庫自動替每個查詢加上條件。每張表都有同一條規則（`brands` 比對的是自己的 `id`）：

```sql
CREATE POLICY brand_isolation ON orders
    TO takotable_app
    USING (brand_id = current_brand_id());
```

`current_brand_id()` 讀取這個**交易**設定的品牌。所以所有存取都要經過 [`database.InBrand`](../apps/api/internal/platform/database/brand.go)：

```go
database.InBrand(ctx, db, brandID, func(tx pgx.Tx) error {
    // 開始交易時已執行 SELECT enter_brand($1)
    // 這裡的任何查詢都只看得到、也只改得到這個品牌
})
```

幾個容易忽略的細節：

- **忘記設定品牌時查不到任何資料**，而不是查到全部。出錯時往安全的方向倒。
- **API 用 `takotable_app` 這個角色連線**，它不是資料表的擁有者。擁有者不受 RLS 限制，所以只用來跑 migration。
- **外鍵是 `(brand_id, id)` 兩個欄位**。PostgreSQL 檢查外鍵時會略過 RLS，只用 `id` 的話，A 品牌的訂單可以指向 B 品牌的來客。
- **不是每個條件都能用索引**。資料庫會先確認每一列屬於目前的品牌，才執行可能洩漏內容的運算，例如範圍重疊 `&&`；`=`、`>` 這類標記為 `LEAKPROOF` 的比較才能用索引。`table_holds.ends_at` 就是為此而加。
- **連角色的權限也縮到最小**：`audit_logs` 只能新增與查詢；`orders`、`bills` 只能修改指定的欄位，API 有 bug 也改不了帳單的金額。
- **停用品牌也由資料庫執行**：`enter_brand` 發現品牌已停用，就把交易改成唯讀，不必在每支 API 檢查。唯一的例外是下載整個品牌的資料：停用時也要留下操作紀錄，所以用 `InBrandEvenIfSuspended` 寫那一筆。

少數情況需要跨品牌，例如「這個人屬於哪些品牌」，做法是提供範圍很小的 view 或函式：

| 名稱 | 用途 |
|---|---|
| `my_memberships` | 登入的人屬於哪些品牌 |
| `public_brands` | 由網址代稱找到品牌（只有名稱與是否停用） |
| `platform_brands`、`set_brand_suspended()` | 平台管理者列出與停用品牌 |
| `anonymize_reservations()`、`anonymize_orders()`、`anonymize_order_notes()`、`anonymize_online_takeouts()` | 清除 12 個月前的個資：訂位的姓名與聯絡方式、外帶的取餐稱呼、餐點備註與沒有印出來的單子、線上外帶的稱呼、電話、內容與取消原因（包含操作紀錄裡的原因） |
| `erase_cancel_reasons()` | 依顧客的要求刪除個資後，清空操作紀錄裡的取消原因。只限目前的品牌；用函式是因為 API 不能修改操作紀錄 |
| `close_stale_waitlist()` | 結束超過 12 小時還沒處理的候位，並清除稱呼與電話 |
| `claim_login_removals()`、`finish_login_removal()` | 取出到期、不屬於任何品牌的登入帳號，以及回報刪除了 |
| `unsettled_line_payments()` | 找出結果不明、要再確認的付款 |
| `takeouts_to_print()` | 找出該開始做、還沒印廚房單的線上外帶 |
| `save_subscription()` | 寫入 Stripe 的訂閱結果 |

函式用 `SECURITY DEFINER`，以擁有者的權限執行，但只能做函式裡寫好的那件事。

### 3.4 讓資料庫保證正確

程式的檢查可能漏掉，也擋不住兩個人同時操作。所以重要的規則都寫成資料庫限制：

| 規則 | 怎麼保證 |
|---|---|
| 同一張桌子同一時間只給一組人 | `EXCLUDE USING gist (table_id WITH =, period WITH &&)`：同桌且時間重疊就拒絕 |
| 一個來客（拆帳時是每一份，外帶是一張訂單）只能有一張有效的帳單 | 部分唯一索引：`UNIQUE (brand_id, visit_id, share_id) NULLS NOT DISTINCT WHERE voided_at IS NULL`，外帶是 `order_id` |
| 同一次點餐不會成立兩次 | `UNIQUE (brand_id, request_id)` |
| 同一組客人不會同時有兩筆 LINE Pay 在扣款 | 部分唯一索引：`UNIQUE (brand_id, visit_id) WHERE status = 'confirming'` |
| 訂單不是內用就是外帶 | `CHECK (num_nonnulls(visit_id, customer_name) = 1)` |
| 上菜加取消不超過點的數量 | `CHECK (served_quantity + cancelled_quantity <= quantity)` |
| 店員一定有 PIN、不會有登入帳號 | `CHECK` 比對 `role` 與欄位是否為空 |

其他慣例：

- **金額用整數**（新台幣沒有小數），不用浮點數。
- **時間用 `timestamptz`**，資料庫存絕對時間，顯示時才換成門市的時區。
- **秘密只存雜湊**：連結的 token 用 SHA-256（本身是夠長的亂數），PIN 用 argon2id（只有 6 位數，要故意算得慢才擋得住猜測）。

### 3.5 migration 與查詢

- **migration**：`00001_init.sql` 開始的 SQL 檔依編號執行，資料庫會記得跑到哪裡（goose）。已合併的檔案不修改，要改就新增一個。
- **查詢**：在 `.sql` 檔寫 SQL，由 sqlc 產生有型別的 Go 函式。

```sql
-- name: FindOrderByRequest :one
SELECT id, visit_id FROM orders WHERE request_id = @request_id;
```

```go
row, err := q.FindOrderByRequest(ctx, requestID) // 產生的，SQL 寫錯會在產生時就失敗
```

---

## 4. 後端（Go）

> 相關決定：[ADR-0002](./adr/0002-package-by-domain-with-ports-at-edges.md)（依領域分套件）、[ADR-0003](./adr/0003-spec-first-openapi.md)（契約先行）。

### 4.1 目錄怎麼分

依**業務領域**分，不是依技術分成 controllers、services、models。要改訂位就只看 `reservation/`。

```text
apps/api/
├── openapi.yaml          API 的契約，所有改動從這裡開始
├── cmd/
│   ├── api/              程式的進入點，把所有東西組裝起來
│   ├── migrate/          執行 migration
│   ├── loadtest/         壓力測試
│   └── dev*/             本機用的模擬登入、LINE Pay、Stripe，以及示範資料
├── db/                   migration 與查詢
└── internal/
    ├── brand/ member/ menu/ reservation/ device/
    │   visit/ order/ bill/ subscription/ ...     業務領域
    ├── access/           誰能進入哪個品牌與門市
    ├── live/             即時更新
    ├── audit/            操作紀錄
    ├── httpserver/       組裝 router 與 middleware
    ├── platform/         和業務無關的工具：資料庫、設定、log、外部服務
    ├── apitest/          整合測試的工具
    └── apigen/ dbgen/    產生的程式，不要手動修改
```

### 4.2 一個請求經過什麼

```mermaid
flowchart LR
    req[請求] --> trace["建立 trace"] --> log["記錄 log"] --> rec["攔截 panic"] --> val["依 openapi.yaml 檢查<br/>格式與登入身分"] --> limit["限制線上訂位次數"] --> h["領域的 Handler"] --> acc["access：檢查權限<br/>並進入品牌的交易"] --> sql["sqlc 查詢"]
```

組裝在 [`httpserver/router.go`](../apps/api/internal/httpserver/router.go)。Handler 不處理 HTTP 細節，只收有型別的輸入、回傳有型別的輸出：

```go
func (h *Handler) ListOrders(ctx context.Context, req apigen.ListOrdersRequestObject) (apigen.ListOrdersResponseObject, error)
```

這個介面由契約產生。`openapi.yaml` 新增一支 API 但沒有實作時，程式編譯不過。唯一不在契約裡的是 `/webhooks/stripe`，它的格式由 Stripe 決定。

**不用登入的 API 都限制次數**：同一個 IP 每分鐘最多 600 次，哪些是公開的由 `openapi.yaml` 的 `security` 決定，新增時會自動套用。上限比一般網站高，因為整間店的客人可能共用一個 Wi-Fi 的 IP。它擋的是單一來源，擋不住從大量 IP 來的攻擊，那需要 AWS WAF（另外收費，目前沒有用）。

**線上訂位另外限制得更嚴**：不用登入、會佔桌位、還會寄信，所以同一個 IP 每小時最多 10 次（[`rate_limit.go`](../apps/api/internal/httpserver/rate_limit.go)），同一個 email 還沒到的訂位也有上限。IP 由 Caddy 填進 `X-Real-IP`，使用者自己送的值會被蓋掉。

**錯誤**統一用 `apierr`：`apierr.Conflict("already_paid", ...)` 會變成 409 與 `{"code": "already_paid"}`。前端用 `code` 找對應語系的訊息，`message` 只給開發者看。其他沒預期的錯誤一律回 500，詳細內容只進 log。

### 4.3 四種身分

| 身分 | 憑證 | 權限入口 |
|---|---|---|
| 管理者、店長（後台） | Cognito 的 access token（JWT） | `access.InBrand` |
| 門市裝置上的操作者 | 輸入 PIN 後取得的操作憑證，12 小時有效 | `access.InBrand`（自動辨識），範圍限制在裝置所在的門市 |
| 顧客 | 不用登入 | 看菜單、訂位用 `access.InShop`；點餐用連結裡的 token，`access.InVisit` |
| 平台管理者 | Cognito token，並屬於 `platform-admin` 群組 | `database.AsPlatformAdmin`，看不到業務資料 |

角色的差別：管理者能進所有門市，店長與店員只能進被指派的。沒有權限和不存在都回 404，不透露資料是否存在。

作廢帳單與「未付款離開」需要**主管授權**：在場的店長以上重新輸入自己的員工編號與 PIN。PIN 連續錯 5 次鎖 15 分鐘。PIN 錯誤時，交易仍然要 commit，否則錯誤次數會跟著復原，永遠鎖不住。取消品項不需要授權，但和前兩者一樣會寫入操作紀錄。

**token 裡的品牌**：打開連結的人沒有登入，API 不知道要設定哪個品牌，而沒有品牌就什麼都查不到。所以 token 的前 16 bytes 是品牌 ID，後面是 32 bytes 亂數（[`platform/token`](../apps/api/internal/platform/token/token.go)）。

### 4.4 同時操作怎麼處理

| 做法 | 用在哪裡 |
|---|---|
| **鎖**：先鎖門市，再檢查，再寫入 | 訂位、入座、換桌、點餐、結帳、離席。兩個人搶最後一桌時，後面的人會等前面的人完成，然後看到桌子已經沒了 |
| **固定的鎖順序**：先門市，再來客或訂位 | 避免兩個交易各拿一個鎖互相等待（死鎖） |
| **樂觀鎖**：更新時比對 `version` | 上菜、取消品項。別人先改過就回傳衝突，請使用者看最新的內容 |
| **冪等鍵**：每次送出帶一個 `requestId` | 點餐與訂位。網路不穩重送時，回傳原本那一筆 |
| **資料庫限制** | 最後一道防線，見 3.4 |

兩種冪等鍵的存法不同。訂單直接存 `request_id`。訂位則用它**推導出連結的 token**（`token.FromRequest`），資料庫只存 token 的雜湊值：重送時算得出同一個連結還給顧客，又不必把連結存下來。

### 4.5 即時更新

顧客點餐後，門市平板幾乎立刻更新：

```mermaid
sequenceDiagram
    participant A as 改資料的請求
    participant DB as PostgreSQL
    participant Hub as live.Hub（Go）
    participant N as Next.js
    participant B as 門市平板
    B->>N: 開啟 EventSource
    N->>Hub: 轉送（帶上憑證）
    A->>DB: 寫入訂單 + NOTIFY（同一個交易）
    DB-->>Hub: commit 之後才送出
    Hub-->>N: event: changed
    N-->>B: event: changed
    B->>N: router.refresh()，重新讀取畫面
```

事件只說「有變動」，**不帶資料**。平板收到後走原本的流程重新讀取，所以權限檢查與資料格式都只有一份。通知和寫入在同一個交易，交易失敗就不會通知。

技術是 SSE（Server-Sent Events），一條單向的 HTTP 長連線。每 15 秒送一次 heartbeat，避免被 CloudFront 當成閒置切斷，瀏覽器也靠它發現連線已經失效；每小時主動斷線一次，讓瀏覽器重連並重新檢查權限。

斷線期間的通知不會補送，所以兩端都在重新連上時整個重讀一次：

- **瀏覽器**（[`lib/live.ts`](../apps/web/src/lib/live.ts)）：每次連上都重新讀取畫面。40 秒沒收到任何訊號就自己重連，中斷超過 10 秒才提示店員。
- **Hub**（[`hub.go`](../apps/api/internal/live/hub.go)）：和資料庫重新連上時，通知所有訂閱的人。

只有門市畫面用這個方式，顧客的頁面見 5.6。

### 4.6 外部服務

領域程式只認介面，不知道實際是誰。例如結帳定義了自己需要的 `Gateway`，由 `platform/linepay` 實作。本機把網址換成模擬服務，業務程式完全不用改。

| 服務 | 本機 | 正式環境 |
|---|---|---|
| 登入 | `cmd/devidp` | Cognito |
| LINE Pay | `cmd/devlinepay` | LINE Pay（預設 sandbox） |
| Stripe | `cmd/devstripe` | Stripe |
| 出單機 | `cmd/devprinter` | 支援 Star CloudPRNT 的機種（還沒用真機測過，S13-4） |
| 寄信 | Mailpit | SES |
| 圖片 | S3Mock | S3 |

處理金流的三個原則：

1. **不在資料庫交易裡呼叫外部服務**。對方可能要等幾十秒，這段時間門市會一直被鎖住。
2. **先記錄「正要做什麼」，再去做**。程式中途當掉時，才知道有哪些付款要追。
3. **結果不明時以對方的紀錄為準**。逾時不代表沒扣款，要再查詢一次。

出單機的方向相反，是它來問我們（[`printer`](../apps/api/internal/printer/cloudprnt.go)）：

1. **POST 詢問**：每隔幾秒一次，同時回報缺紙等狀況。有工作就回它的編號。
2. **GET 取單**：這時才把文字畫成圖片（[`ticket`](../apps/api/internal/ticket/ticket.go)），中文不受出單機的字型限制。
3. **DELETE 回報**：印完才算完成。沒有收到回報就再給一次，所以可能重複、不會遺漏。

廚房單和訂單在同一個交易寫入（[`kitchen.go`](../apps/api/internal/order/kitchen.go)）：訂單成立就一定有單子，被拒絕就不會印。晚一點才要拿的線上外帶例外，由背景工作在該開始做的時間印（[`takeout/kitchen.go`](../apps/api/internal/takeout/kitchen.go)）。

錢櫃由取單的回應標頭打開，規則和單子相反：**單子至少印一次，錢櫃最多開一次**。只有第一次取走、而且在 1 分鐘內的工作才會開，重送或離線很久才恢復時不開，避免沒有人在場時彈開。

內容和傳送的方式分開，斷網時才能改走店內網路（切片 19）。

### 4.7 可觀測性

- **log**：JSON 格式，每一行都有 `trace_id`，可以找出同一個請求的所有紀錄。
- **trace**：一個請求花的時間分在哪裡，包含每個 SQL 與外部呼叫。只記錄 SQL，不記錄參數，因為裡面有顧客的姓名與電話。
- **指標與告警**：延遲、連線池與付款狀態。
- **健康檢查**：`/healthz` 只代表程序有在執行；`/readyz` 還會確認資料庫。正式環境每 30 秒檢查一次網頁與 `/readyz`，5 分鐘沒有成功就告警。

所有品牌共用一個連線池，所以每條連線都有等待上限（[`database/pool.go`](../apps/api/internal/platform/database/pool.go)）：等鎖最多 3 秒，超過就回「忙碌中」並歸還連線，一家門市卡住才不會拖垮其他品牌。

本機執行 `make observe`：

- `http://localhost:3001`（Grafana）：「系統健康」儀表板，看錯誤率、回應時間、卡住的 LINE Pay 付款，以及最慢與出錯最多的 API。只給維運的人看；餐廳的營業數字在後台的總覽。
- `http://localhost:16686`（Jaeger）：看單一請求的 trace。
- `http://localhost:9091`（Prometheus）：自己查指標，看告警的狀態。

正式環境用 CloudWatch。

### 4.8 背景工作

沒有另外的排程服務，都在 API 程序裡執行，由 [`cmd/api/main.go`](../apps/api/cmd/api/main.go) 啟動：

| 工作 | 多久一次 | 做什麼 |
|---|---|---|
| `AnonymizeDaily` | 啟動時，之後每 24 小時 | 清除滿 12 個月的個資；結束忘記處理的候位 |
| `RemoveLoginsDaily` | 啟動時，之後每 24 小時 | 刪除離開所有品牌滿 7 天的人的 Cognito 帳號；本機不執行 |
| `SettleLoop` | 30 秒 | 處理結果不明的 LINE Pay 付款與還沒成功的退款 |
| `takeout.PrintLoop` | 15 秒 | 印出該開始做的線上外帶 |
| `hub.Listen` | 持續 | 接收資料庫的變動通知 |

重複執行都沒有影響，所以部署時新舊兩個程序同時存在也沒關係。

刪除登入帳號要改兩個系統，所以先在資料庫提交「開始刪除」，再呼叫 Cognito，失敗就下一次再試。開始刪除之後，`members` 的 trigger 不讓這個人加入品牌：access token 在帳號刪除之後還能用一小時，這時加入的話，成員資料會對應到一個不能登入的帳號。平台管理者只在 Cognito 的群組裡，不一定屬於哪個品牌，所以刪除前先查群組。

---

### 4.9 匯出整個品牌的資料

在 [`internal/export`](../apps/api/internal/export)。管理者下載一個 ZIP，裡面每一類資料一個 CSV。檔案可能很大，所以邊查詢、邊壓縮、邊送出，伺服器不存檔案：

- **同一個時間點**：`database.InBrandSnapshot` 用 `REPEATABLE READ` 開始交易，之後的查詢看到的都是開始那一刻的資料。預設的 `READ COMMITTED` 是每個查詢各看各的，會出現帳單有、訂單卻沒有的情況。
- **每次只讀一週**：帳單、訂單與操作紀錄分批查詢，記憶體不會隨資料量增加。一年 7 萬張訂單、29 萬道餐點，在測試機器上約 4 秒，檔案約 3 MB。
- **中途失敗要讓瀏覽器知道**：開始送出之後，狀態碼已經是 200，改不了。這時把寫入期限設成過去的時間，讓連線中斷，瀏覽器就會顯示下載失敗。成功時反而要把期限清掉，因為同一條連線會留給下一個請求使用。
- **不會一直佔著資料庫連線**：對方 20 秒沒有接收就中斷，全部最多 10 分鐘，同一個品牌一次一份。
- **先寫操作紀錄才開始送**：下載到一半中斷也查得到。

新增存放品牌資料的資料表時，`TestEveryTableIsExportedOrExcused` 會失敗，提醒決定要不要匯出。

## 5. 前端（Next.js）

> 相關決定：[ADR-0001](./adr/0001-rewrite-as-go-nextjs-monorepo.md)、[ADR-0005](./adr/0005-staff-auth-via-cognito.md)（登入）。

### 5.1 目錄怎麼分

```text
apps/web/
├── messages/{zh-TW,en}.json     所有介面文字
├── e2e/                         用真的 Chrome 測試
├── demo/                        把系統的畫面存成公開示範
└── src/
    ├── proxy.ts                 每個請求最先經過的地方
    ├── app/[locale]/
    │   ├── site/                產品首頁
    │   ├── app/                 後台、/pos 門市裝置、/platform
    │   └── shop/[brand]/        顧客頁
    ├── app/auth/                登入、回跳、登出
    ├── features/                點餐、訂單、結帳、訂位、選桌、供應狀態、首頁示範
    ├── components/              共用元件，ui/ 是 shadcn 的基本元件
    └── lib/                     呼叫 API、cookie、日期、金額
```

資料夾名稱和網址的關係由 `proxy.ts` 決定。瀏覽器看到 `sushi-go.網域/o/abc`，內部其實是 `app/[locale]/shop/sushi-go/o/abc`。

### 5.2 proxy.ts 做四件事

[`proxy.ts`](../apps/web/src/proxy.ts) 在頁面之前執行：

1. 依網域決定是首頁、後台還是顧客頁。
2. 後台沒有登入就轉去登入；token 過期就用 refresh token 換新的，使用者不會察覺。
3. 決定語系。產品首頁看網址（`/en`），其他頁面看 cookie。
4. 加上 Content-Security-Policy（[`content-security.ts`](../apps/web/src/lib/content-security.ts)）：頁面就算被插入惡意內容，瀏覽器也不會載入外站的程式、把資料送到外站，或讓別的網站嵌入。頁面要用到新的外部網域時，要在這裡加上，否則會被瀏覽器擋下。

登入的檢查是為了體驗，**不是安全的依據**。真正的權限檢查在 Go API。

### 5.3 讀取與修改資料

Next.js 有兩種元件：

- **Server Component**（預設）：只在伺服器執行，可以直接呼叫 API。瀏覽器收到的是產生好的結果，不會收到這段程式。
- **Client Component**（檔案開頭有 `"use client"`）：程式也會送到瀏覽器執行，用在購物車、對話框這類需要互動的地方。第一次打開頁面時，它一樣先在伺服器產生 HTML，再由瀏覽器接手（hydration），所以**不等於** client side render。

**讀取**：頁面在伺服器端呼叫 Go，用 `load()` 統一處理找不到、登入過期等情況。

```tsx
const orders = await load(api.GET("/brands/{brand}/locations/{location}/orders", { params }));
//                                ▲ 路徑、參數與回傳型別都由 openapi.yaml 產生，打錯字編譯不過
```

**修改**：用 Server Action，也就是可以直接給表單使用的伺服器函式。

```ts
"use server";
export async function placeOrder(token: string, _: ActionState, form: FormData) {
  return change(async () => {
    unwrap(await api.POST("/visits/orders", { body: { token, ...orderFrom(form) } }));
  }); // 失敗時是 { error: "already_paid" }，由表單翻譯成訊息
}
```

[`attempt.ts`](../apps/web/src/lib/api/attempt.ts) 有四種包裝，差別在什麼時候重新讀取畫面：`save` 是成功才讀，`change` 是失敗也讀（別人可能剛改過），`attempt` 都不讀。`savePublic` 和 `save` 相同，另外清掉這個品牌的公開菜單快取（5.8）。

所以這個專案**沒有**用 Redux 或 React Query：伺服器資料由伺服器產生，瀏覽器只保存購物車這種還沒送出的狀態。

### 5.4 登入與 cookie

| Cookie | 內容 | 有效期 |
|---|---|---|
| `pp_access` | access token | 比 token 早一分鐘到期 |
| `pp_refresh` | 換新 token 用 | 30 天 |
| `pp_device` | 這台平板綁定哪家門市 | 400 天 |
| `pp_operator` | 目前輸入 PIN 的人 | 12 小時 |
| `pp_recent` | 在這台平板上輸入過正確 PIN 的人（最多 8 位），換人時點名字用 | 400 天，重新綁定時清空 |
| `pp_email` | 目前登入的 email，只用來顯示 | 30 天 |
| `pp_login` | 登入途中的 state、nonce 與 PKCE | 10 分鐘，用完就刪 |
| `pp_visit` | 顧客付 LINE Pay 之前的點餐頁，付款後才回得去 | 1 小時 |

都是 `httpOnly`（JavaScript 讀不到）、`SameSite=Lax`（擋掉多數跨站請求偽造），而且沒有設定 `domain`，只屬於寫入它的那個網域。`pp_visit` 在品牌的子網域，其他都在 `app.`，所以顧客頁拿不到後台的憑證。

### 5.5 語系

所有文字放在 `messages/`，依功能分組，程式裡用 `useTranslations("Orders")` 取得一組，再用 `t("served")` 取出文字。有測試確認中英文的項目一致，漏翻會失敗。

### 5.6 畫面怎麼保持最新

`router.refresh()` 會讓伺服器重新產生目前的頁面，瀏覽器收到結果後只更新不同的地方，所以購物車這類瀏覽器裡的狀態不會消失。差別在於**誰決定什麼時候更新**：

| 方式 | 用在哪裡 | 多快看到 |
|---|---|---|
| 送出表單之後（`save`、`change`） | 所有修改 | 立刻 |
| 伺服器通知（SSE，4.5） | 門市裝置與後台的門市畫面 | 通常一秒左右 |
| 定時查詢，有變動才重新讀取（[`RefreshEvery`](../apps/web/src/components/refresh-every.tsx) 加上 `unless`） | 顧客點餐頁，每 15 秒 | 最慢等一輪 |
| 定時重新讀取（`RefreshEvery`） | 付款結果不明時 5 秒；後台等待訂閱結果時 3 秒、當天的訂位 60 秒 | 最慢等一輪 |

**為什麼顧客的點餐頁不用 SSE**：通知以門市為單位，一桌點餐會讓全店的手機一起重新讀取。門市裝置只有幾台，沒有這個問題。

**為什麼不用 WebSocket**：只需要伺服器通知瀏覽器，修改走一般的請求就好。SSE 是普通的 HTTP，斷線時瀏覽器還會自己重連。

**點餐頁怎麼知道有沒有變**：手機查詢 `/o/{token}/version`，和頁面上的版本不同才重新讀取。產生整頁很花 CPU，全滿時又有大量手機開著，所以只有這一頁這樣做。

- **版本由內容算出**：[`LookupVisit`](../apps/api/internal/visit/handler.go) 把這一桌的訂單、桌號、付款狀態和門市菜單一起算成雜湊。如果改用「每次修改就加一」，點餐、上菜、改價等每個地方都要記得加，漏一個就看不到變動。
- **版本跟著頁面一起產生**，不是由手機第一次查詢決定，才不會漏掉這之間的變動。
- **版本包含網站的建置編號**（[`page-version.ts`](../apps/web/src/lib/page-version.ts)），部署後開著的頁面才會換成新的程式；舊程式送出的表單，新的伺服器不認得。

### 5.7 斷線時怎麼辦

店裡的 Wi-Fi 不可靠，所以每一種操作都要想好「沒收到回應」怎麼辦：

- **送出表單**：[`replyOf`](../apps/web/src/lib/reply.ts) 把沒有回應轉成表單的錯誤訊息，填到一半的內容才不會被錯誤頁蓋掉。
- **請求卡住**：Next.js 一次只執行一個 Server Action，`router.refresh()` 也排在同一個佇列，所以一個沒有回應的請求會讓廚房的畫面默默停住。門市裝置用 [`limitActions`](../apps/web/src/lib/action-timeout.ts) 在 30 秒後中止。Server Action 沒有設定逾時的方法，只能從 `fetch` 攔截；顧客頁不攔截，因為 LINE Pay 扣款最久要等 45 秒。
- **API 出錯**：[`change`](../apps/web/src/lib/api/attempt.ts) 被拒絕時會重新讀取，但連不上 API 時不讀取，否則原本的畫面會被換成錯誤頁。門市裝置真的變成錯誤頁時，用 [`recover`](../apps/web/src/lib/recover.ts) 每 5 秒自己再試。`error.tsx` 要用 `retry`，不能用 `reset`：`reset` 不會重新讀取資料。
- **再送一次**：帶同一個識別碼，API 才認得出是重送（4.4）。訂位表單用 [`RequestId`](../apps/web/src/lib/request-id.ts)，只在**不確定有沒有成功**時沿用，收到明確的結果就換新的。點餐的識別碼跟著購物車（[`cart.ts`](../apps/web/src/lib/cart.ts)），內容改變才換。
- **按上一頁**：送出表單後，瀏覽器留著的頁面都會清掉，Next.js 按上一頁時找不到也不會自己讀取。骨架畫面裡的 [`RefreshMissing`](../apps/web/src/components/refresh-missing.tsx) 會在連得到時重新讀取。
- **定時更新**：先用 [`reachable`](../apps/web/src/lib/reachable.ts) 確認連得到；點餐頁查詢版本時就知道了，不另外確認。`router.refresh()` 讀取失敗會改成整頁載入，斷線時就會變成瀏覽器的錯誤頁。
- **店裡斷網時不收顧客的訂單**：顧客用自己的行動網路，訂單仍然送得到，廚房卻看不到。所以門市裝置每 20 秒回報一次（[`presence.ts`](../apps/web/src/lib/presence.ts)），螢幕關掉或離開頁面之前回報「不看了」。最後一次回報是開著、又超過 60 秒沒有下一次，就回 `location_offline`。不用 SSE 的連線判斷：斷網時伺服器寫進已經失效的連線，還會成功好幾分鐘。
- **廚房的畫面沒有開著**：回報時一起說明在看哪一頁，伺服器只記下最後一次看著「廚房」的時間（`devices.kitchen_seen_at`）。休眠、斷線與停在輸入 PIN 的畫面都會讓它不再更新，不用分別處理；主動換到其他頁面才清掉。和出單機一樣，沒有連線時不會有通知，所以畫面每分鐘讀取一次；恢復時則立刻通知。
- **購物車**：存在 `sessionStorage`，重新整理後還在，關閉分頁就清除。
- **離線收銀機**（[ADR-0009](adr/0009-offline-register-event-log.md)）：店長指定的那一台，平常就由 [`keeper.tsx`](../apps/web/src/features/offline/keeper.tsx) 把 `/pos/offline` 這一頁連同程式、樣式存進 Cache Storage，把菜單與每一桌的金額存進 IndexedDB。[`pos-sw.js`](../apps/web/public/pos-sw.js) 這個 service worker 只在門市頁面連不上時轉到那一頁，不快取其他頁面，平常的行為完全不變。那一頁全部在瀏覽器產生，所以**不能加上跟著登入的人改變的內容，也不能用 `dynamic import`**：沒有出現在網頁裡的檔案不會存下來。
  離線時的畫面是「最後一次存的資料」加上「還沒反映在裡面的紀錄」，每次重新算出來（[`board.ts`](../apps/web/src/lib/offline/board.ts)），不直接修改資料。恢復後由 [`sync.ts`](../apps/web/src/lib/offline/sync.ts) 依序上傳，全部傳完才換成新的資料，並在**同一個 IndexedDB 交易**裡刪掉已經反映的紀錄，所以中間任何一步斷線都不會多算或少算。

### 5.8 頁面在什麼時候產生

| 頁面 | 什麼時候產生 | 為什麼 |
|---|---|---|
| 產品首頁 | 建置時（SSG） | 內容只跟著程式改變 |
| 公開菜單 `/{location}/menu` | 第一次有人打開時，之後都用快取（ISR） | 每位顧客看到的都相同 |
| 其他頁面 | 先送出建置時產生的骨架，再串流補上內容（PPR） | 依登入的人而不同，或必須是最新的 |

**公開菜單的快取**（[`shop.ts`](../apps/web/src/lib/shop.ts) 的 `getPublicMenu`）：

- 會影響公開菜單的修改（餐點、供應狀態、門市名稱、停用品牌）都用 `savePublic`，下一位打開的顧客就看到新的內容。**新增這類修改時也要用它**；忘了的話，最慢約一分鐘後才會更新。
- 一般的修改不會清掉它。以前每次修改都清掉全站的快取，但隨時都有門市在點餐，等於沒有快取。
- 點餐時用的是 `getShopMenu`，永遠讀取最新的菜單，才不會點到剛售完的餐點。
- 快取只放在記憶體，重新部署就清空。
- **不能讓 CloudFront 快取顧客頁**：語系存在 cookie，同一個網址有中英文兩種內容，而且清除快取時不會通知 CloudFront。

---

## 6. 跟著五個流程走一遍

建議打開編輯器，邊看邊找到對應的檔案。

### 6.1 顧客線上訂位

1. 顧客選門市、日期與人數。`GetBookingDay` 由營業時間算出時段（[`slots.go`](../apps/api/internal/reservation/slots.go)），再看每個時段還有沒有桌子。
2. 送出後，`book()`（[`handler.go`](../apps/api/internal/reservation/handler.go)）在一個交易裡：
   1. 鎖住門市。
   2. 這是重送嗎？是的話直接回傳原本那一筆。要在找空桌之前檢查，因為桌子正是被自己先前那一筆佔用。
   3. 重新檢查這個時間真的可以訂。不能相信前端傳來的時間。
   4. `assign()`（[`assign.go`](../apps/api/internal/reservation/assign.go)）挑桌子：先求桌數最少；要併桌時選座位圖上靠得最近的（量桌邊的距離，不看桌號）；一樣近時選總座位最少的，把大桌留給大組。
   5. 寫入 `reservations` 與 `table_holds`，通知門市。
3. **交易結束後才寄確認信**。寄信失敗不會讓訂位消失，也不會在寄信時一直鎖著門市。
4. 信裡的連結是 `/r/{token}`，顧客可以自己查看與取消。

**成員在後台或門市裝置管理訂位**（[`features/reservations/`](../apps/web/src/features/reservations/)）：

- `ListReservations`（[`board.go`](../apps/api/internal/reservation/board.go)）一次回傳整天的座位圖、訂位與桌位佔用。切換時間由前端計算（[`day.ts`](../apps/web/src/features/reservations/day.ts)），不用再問伺服器；換日期才重新讀取。
- 前端算出的空桌只用來顯示。送出後 `pickTables()`（[`update.go`](../apps/api/internal/reservation/update.go)）會在鎖住門市之後重新檢查，桌子剛被訂走時回傳 `table_unavailable`。
- 修改訂位在同一個交易裡先放開原本的桌子、再保留新的，所以可以往後延半小時而留在原桌；失敗時全部復原。客人遲到時，只要桌子從現在起空著就能換過去。鎖的順序固定是門市、訂位、桌位佔用，和取消、入座相同，才不會互相等待。

### 6.2 掃碼點餐

```mermaid
sequenceDiagram
    participant G as 顧客手機
    participant W as Next.js
    participant A as Go API
    participant D as PostgreSQL
    G->>W: 開啟 /o/{token}
    W->>A: POST /visits/lookup
    A->>D: token → 品牌 → 來客
    W-->>G: 菜單與已點的餐
    G->>W: 送出（Server Action，帶 requestId 與預期總額）
    W->>A: POST /visits/orders
    A->>D: 鎖門市 → 鎖來客（離席了嗎？）
    A->>D: 送過了？結帳了？餐點還有嗎？
    A->>A: 用資料庫的價格重新計算
    A->>D: 取號、寫入訂單與品項快照、NOTIFY
    A-->>G: 完成，門市平板同時更新
```

主要在 [`order.go`](../apps/api/internal/order/order.go) 的 `place()`，值得逐行讀。三個重點：

- **價格由伺服器計算**。前端只傳「我看到的總額」，不一樣就代表剛剛改價，請顧客重新確認。
- **品名與價格存成快照**，之後改菜單不會影響已經成立的訂單。
- **確定成立才取號**，重送或被拒絕的訂單不會用掉號碼。

### 6.3 LINE Pay 付款

```mermaid
stateDiagram-v2
    [*] --> pending: 建立付款，把顧客帶到 LINE Pay
    pending --> confirming: 顧客授權後回來
    pending --> failed: 顧客取消，或金額已經改變
    confirming --> paid: 扣款成功，成立帳單
    confirming --> failed: 確定沒有扣款
    confirming --> pending: 顧客其實還沒授權
    paid --> refunding: 帳單作廢
    refunding --> refunded: 退款完成
```

在 [`line_pay.go`](../apps/api/internal/bill/line_pay.go)。`confirm()` 分成三段：

1. 短交易：確認金額沒變，把狀態改成 `confirming`。
2. **不在交易裡**：呼叫 LINE Pay 扣款，最久等 45 秒。
3. 短交易：依結果寫入 `paid` 或 `failed`，並建立帳單。

第 2 步之後程式當掉或逾時的話，狀態會停在 `confirming`。`SettleLoop` 每 30 秒找出超過 90 秒還沒有結果的付款，向 LINE Pay 查詢真正的結果。這段期間不能用現金重複結帳，由部分唯一索引與程式一起擋下。

**線上外帶**走同一個流程，只是付款時還沒有訂單（[`takeout/online.go`](../apps/api/internal/takeout/online.go)）：第 1 步多做 `Ready()`，確認取餐時間、餐點與價格都還可以；第 3 步先做 `Establish()` 建立訂單，再建立帳單。`Ready()` 可以拒絕，因為還沒扣款；`Establish()` 不能拒絕，因為錢已經收了。

### 6.4 店員結帳、離席與作廢

店員收現金或刷卡時，「結帳」和「離席」是兩個動作，客人付完錢可以繼續坐：

1. **結帳**：`checkout()`（[`bill/handler.go`](../apps/api/internal/bill/handler.go)）鎖住門市與來客，確認金額和店員看到的相同，再建立帳單。剛好有人加點就會被拒絕，不會漏收。沒有「未付款的帳單」：還沒付錢就是還沒有帳單。
2. **離席**：`end()`（[`visit/handler.go`](../apps/api/internal/visit/handler.go)）填上 `left_at`，把 `table_holds` 縮短到現在，桌子就空出來，點餐連結也失效。還有錢沒付時會被拒絕，只能由主管核准「未付款離開」。
3. **作廢**：主管核准後填上 `voided_at`，之後可以重新結帳，客人已經離開也可以。用 LINE Pay 付的會自動退款。

**拆帳**先把每一份的金額存成 `bill_shares`，之後每一份各自結帳、各自成為一張帳單（[`bill/split.go`](../apps/api/internal/bill/split.go)，金額怎麼分在 [`order/split.go`](../apps/api/internal/order/split.go)）：

- 有帳單不代表付清，所以「有沒有付清」一律問資料庫函式 `visit_paid()`，不要自己查 `bills`。
- 還沒有人付款時，改了訂單或折扣會自動取消拆帳；付了一份之後就不能再改（`order.PrepareChange`）。所以每一份的加總永遠等於應付金額。
- 之後串接電子發票時，一張帳單一張發票，拆帳不用另外處理。

作廢後改天才重新結帳時，`sold_at` 沿用最近作廢的那一張，所以金額算在原本那一天；`paid_at` 仍然是在系統上結帳的時間。作廢是從那一天扣掉的，補回來也要在同一天，兩天的對帳才不會一多一少。

斷網時先用紙本記帳、恢復後**補登**的，店員會填實際收款的時間（`received_at`，最多七天前），`sold_at` 跟著它。現金清點看的是 `paid_at`，所以補登的現金算在下一次清點，不會落在已經清點過的時段而漏掉。

### 6.5 後台登入

1. 開啟 `app.網域`，`proxy.ts` 發現沒有 `pp_access`，轉到 `/auth/login`。
2. 產生 state、nonce 與 PKCE 的亂數存進 cookie，轉到 Cognito 的登入頁。密碼從頭到尾不經過我們的伺服器。
3. Cognito 帶著一次性的 code 回到 `/auth/callback`，Next.js 在伺服器端用它換 token，存進 cookie。
4. 之後每次呼叫 Go 都帶 `Authorization: Bearer ...`。Go 用 Cognito 的公開金鑰驗證簽章，取出使用者 ID，再查 `members` 決定角色。**角色不在 token 裡**，所以改了權限立刻生效。

---

## 7. 開發、測試與部署

### 7.1 本機

`make dev` 啟動所有服務，改程式會自動重新載入。第一次使用再執行 `make seed`，建立示範品牌「ABC熱炒」（[`internal/devseed`](../apps/api/internal/devseed/devseed.go)，直接呼叫 API 的 handler，所以資料一定合法）。常用的網址：

| 網址 | 內容 |
|---|---|
| `http://app.localhost` | 後台 |
| `http://app.localhost/pos` | 門市裝置，要先在後台綁定 |
| `http://abc.localhost` | 示範品牌的顧客頁 |
| `http://localhost:8025` | 寄出的信（Mailpit） |

改了某個東西之後要執行什麼：

| 改了 | 執行 |
|---|---|
| `openapi.yaml` | `make gen-api gen-web` |
| `db/queries/*.sql` | `make gen-sql` |
| 新增 migration | `make migrate`，再 `make gen-sql` |
| 介面文字 | 兩個語系都要改 |

### 7.2 測試的分工

| 種類 | 測什麼 | 例子 |
|---|---|---|
| 單元測試 | 純計算 | 時段、分配桌位、訂單金額 |
| 整合測試 | 真的 PostgreSQL + 完整的 API | 每個領域的 `*_test.go`，用 `apitest` 啟動 |
| 隔離測試 | 每張表都看不到別的品牌 | [`brand_test.go`](../apps/api/internal/platform/database/brand_test.go) |
| 前端測試 | 購物車、網域判斷、語系是否一致 | `*.test.ts` |
| E2E 測試 | 用真的 Chrome 走完關鍵流程 | [點餐到結帳](../apps/web/e2e/order-to-checkout.spec.ts)、[顧客線上訂位](../apps/web/e2e/guest-booking.spec.ts)、[換桌](../apps/web/e2e/moving-tables.spec.ts)、[斷線與恢復](../apps/web/e2e/offline.spec.ts)、[各裝置的點餐版面](../apps/web/e2e/ordering-layout.spec.ts)、[廚房畫面](../apps/web/e2e/kitchen.spec.ts)、[桌況與下一步](../apps/web/e2e/floor-states.spec.ts)、[換人與自動鎖定](../apps/web/e2e/operator-switch.spec.ts)、[出餐到打烊](../apps/web/e2e/service-to-closing.spec.ts)、[拆帳](../apps/web/e2e/split-bill.spec.ts)、[成員與停用品牌](../apps/web/e2e/team-and-suspension.spec.ts)，`make test-e2e` |

開發流程（先寫情境，再寫會失敗的測試）見 [`docs/agents/testing.md`](./agents/testing.md)；餐廳現場的情境與對應的測試見 [`docs/scenarios.md`](./scenarios.md)。

整合測試用真的資料庫，因為這個專案最重要的規則（RLS、鎖、限制）都在資料庫裡，用假的資料庫測不到。

### 7.3 CI 與部署

```text
開 PR ──► CI：lint、測試、E2E、產生的程式碼是否最新、Terraform 格式、建置映像檔
  │
合併到 main ──► 再跑一次 CI ──► Deploy
                                 ├─ 沒有設定網域或主機沒在執行：略過
                                 └─ 建置 → 推到 ECR → QA → 等人核准 → prod（同一個映像檔）
```

主機更新的步驟在 [`up.sh`](../infra/deploy/host/up.sh)：讀設定、跑 migration、換上新版本、檢查。**先改資料庫再換程式**，所以 migration 必須讓舊程式也能執行。例如要刪欄位，得先部署不再使用它的程式，下一次才刪。

另外還有三個不影響合併的自動檢查：

- **Vulnerabilities**：每週掃描 Go 程式實際用到的已知漏洞。
- **Dependabot**：每月開 PR 更新套件，安全性更新則是發現就開。
- **Load test**：修改壓力測試時執行，也可以手動執行。

### 7.4 撐得住多少門市

壓力測試模擬每家門市 20 桌全滿、每桌兩支手機，主機限制成和正式環境相同的大小。完整的數字與限制見 [load-test.md](./load-test.md)，重點是：

- 在 GitHub 的測試機器上，每次都撐得住 **30 家全滿**。**正式主機還沒有測過**，而且 CPU 較舊。
- **最先到頂的是 Next.js**，不是資料庫。它只有一個程序，主要用一個核心產生畫面；40 家時 API 與資料庫各用不到半個核心。
- 原本只撐得住 10～20 家：約 85% 的頁面來自顧客手機每 15 秒的重新讀取，大多數時候內容沒有變。改成有變動才重新讀取（5.6）之後，才增加到 30～40 家。

這也示範了為什麼要先量測再改善：如果憑直覺先去調整 SQL，幫助會很有限。

---

## 8. 還沒完成與還沒驗證的部分

| 項目 | 狀態 |
|---|---|
| QA 與 prod（網域、CloudFront、自動部署與核准） | 程式寫好、語法檢查通過，正式環境的 compose 也在本機跑過。**沒有在 AWS 上套用**，要先買網域。最不確定的是 VPC origin 能不能連到公有子網路的主機，備案寫在 ADR-0007 |
| VPC、EC2、RDS | 2026-12 在 AWS 建立並測試過，之後拆掉 |
| Cognito、S3、SES | 只用本機的模擬服務測過。SES 的新帳號只能寄給驗證過的 email，要對外寄信得另外申請 |
| LINE Pay | 只用自己寫的模擬服務測過，沒有接過 LINE Pay 的 sandbox |
| 訂閱收費 | **決定不使用 Stripe**，因為不支援台灣的商家。現有的串接要換成台灣的金流（見 [payment-accounts.md](payment-accounts.md)） |
| CloudWatch 告警 | 沒有實際觸發過 |
| 用真的手機掃 QR code | 沒有測過 |
| 正式主機的效能 | 沒有測過，目前的數字來自 GitHub 的測試機器（7.4） |
| 資料庫備份 | prod 設定成備份 7 天並開啟刪除保護（[`database.tf`](../infra/modules/app/database.tf)），但**還沒有建立過，也沒有練習過還原**。QA 不備份 |
| 隱私權政策 | 訂位頁與線上外帶頁只有簡短說明用途、保存期限與提早刪除要找店家，還沒有完整的政策頁，只有[初稿](legal/privacy.md)。顧客要求查詢或刪除時，管理者在「顧客資料」用電話處理（`internal/reservation/guest_data.go`）。系統會收顧客的姓名、電話與 email，正式營運前要補上 |

目前不支援的功能（電子發票、刷卡機連線等）與原因在 [`scenarios.md`](./scenarios.md#不支援的情境)；給真正的餐廳使用前要補的部分，規劃在 [`roadmap.md`](./roadmap.md#給真正的餐廳使用)。

---

## 9. 建議的學習順序與練習

一次只讀一個主題，並且實際改改看。做練習時開一個分支，不要直接改 `main`。

| 順序 | 讀什麼 | 練習 |
|---|---|---|
| 1 | 執行 `make dev` 與 `make seed`，用「ABC熱炒」從訂位走到結帳，再自己開一個品牌 | 用兩個瀏覽器視窗，看顧客點餐時門市畫面怎麼更新 |
| 2 | 第 6.2 節與 `order.go` 的 `place()` | 在 `price.go` 故意拿掉「總額不同就拒絕」的檢查，先猜哪個測試會失敗，再執行看看 |
| 3 | 第 3.3 節與 `00002_brands_locations_members.sql` | 用 `psql` 以 `takotable_app` 登入，不設定品牌直接 `SELECT * FROM orders`，看看結果；再執行 `enter_brand` 試一次 |
| 4 | 第 4.2、5.3 節 | 替餐點加一個「熱量」欄位，從 migration、`openapi.yaml`、API 一路做到畫面。這個練習會碰到整個專案的每一層 |
| 5 | 第 4.4 節與 `table_holds` | 在 `book()` 暫時拿掉 `LockLocation`，執行 `reservation` 的測試，說明資料庫的限制怎麼接手、回傳的錯誤又差在哪裡 |
| 6 | 第 4.7 節 | 執行 `make observe`，點一次餐，在 Jaeger 找出最慢的 SQL |
| 7 | 第 6.3 節與 `line_pay.go` | 想一想：在三個步驟中的任何一行當機，結果分別是什麼？ |
| 8 | 第 5.6、7.4 節與 `refresh-every.tsx` | 用 `make preview` 打開點餐頁，在瀏覽器的 Network 面板看每 15 秒送出什麼；再從後台改價，看多送了什麼、收到多大的內容。想一想，為什麼版本不能由手機第一次查詢決定 |
| 9 | 第 5.7 節、`cart.ts` 與 `request-id.ts` | 在 Network 面板切成離線後送出訂單，恢復後再送一次，確認只成立一張；想一想，為什麼購物車的內容一改就要換新的識別碼 |
| 10 | 第 6.4 節與 `bill.sql` | 結帳、作廢、再結帳，用 `psql` 看 `bills` 多了幾筆、`paid_at` 與 `sold_at` 差在哪裡 |
| 11 | 第 2 節與 `infra/modules/app/network.tf` | 對照圖找出每個資源，說明為什麼 RDS 從網際網路連不到 |

看不懂某個決定時，先查 ADR；看不懂某個名詞時，先查 GLOSSARY。
