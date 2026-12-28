# 部署在單台 EC2（Docker Compose）加 RDS PostgreSQL

對外入口是 CloudFront，掛 ACM 的萬用憑證（`*.pointpro.xxx`）負責 HTTPS 並快取靜態檔；SSE 經過 CloudFront 時每 15 秒送 heartbeat，避免 30 秒閒置被切斷。後方的 Go API、Next.js 與 Caddy（內部反向代理，CloudFront 到 origin 之間也走 HTTPS）以 Docker Compose 跑在一台 EC2 t4g.small 上；資料庫是私有子網路裡的 RDS PostgreSQL db.t4g.micro；映像檔放 ECR，GitHub Actions 透過 SSM 部署；網域與 DNS 用 Route 53，全部以 Terraform 管理。預算是每月約 US$25–35（先用新帳號的 credits），即時推播用 SSE 需要長連線，而這個組合能練到 VPC、IAM、RDS、容器與 CI/CD，成本又最可控。環境只有本機與正式兩個。

## Considered Options

- **ECS Fargate + ALB**：較接近大型團隊做法，但 ALB 固定費用會擠壓預算；同一份容器映像檔日後可以搬過去當延伸練習。
- **Lambda + API Gateway + Aurora Serverless v2**：閒置成本接近零，但與 SSE 長連線不合，且 VPC 內的 Lambda 要連外（LINE Pay、SES）需要 NAT，複雜度與費用都上升。

## 2026-12 修訂：放在台北，學習階段正式環境不常駐

**Region 是 `ap-east-2`（台北）**。和東京比較（2026-12 實測與查 AWS 公開價目表）：

| | 台北 `ap-east-2` | 東京 `ap-northeast-1` |
|---|---|---|
| 從台灣連線的延遲（TCP 連線，最快一次） | 19 ms | 44 ms |
| EC2 t4g.small | $0.0194 / 小時 | $0.0216 / 小時 |
| RDS db.t4g.micro 單一 AZ | $0.023 / 小時 | $0.025 / 小時 |
| 服務數量 | 121 | 194 |

Point Pro 用到的服務（EC2、RDS、Cognito、SES、ECR、Systems Manager、S3、ACM、Route 53、CloudFront、CloudWatch、KMS、Secrets Manager、EventBridge）台北都有。顧客的訂位與聯絡資料留在台灣，也比較容易說明個資的處理方式。代價是台北是 opt-in region、服務較少，AWS 的新服務通常較晚上線。

**原本「每月約 US$25–35」的估計是用美東（us-east-1）的價格算的**。在台北，同樣的配置常駐一個月約 US$42：EC2 與 RDS 就佔了約 $31，再加上磁碟、公有 IPv4、Route 53 與網域。

**在有真正的餐廳使用之前，正式環境不常駐**：平常用 `make dev` 在本機開發，需要練習或驗證部署時才 `terraform apply` 建立，用完就 `terraform destroy`。資源分成兩類：

- **按小時計費的，用完就拆**：VPC、EC2、公有 IPv4、RDS。整組每小時約 US$0.05，練 3 小時約 $0.15。
- **免費或幾乎免費、而且重建很麻煩的，常駐**：`infra/bootstrap`（state bucket、預算、OIDC role）、Route 53 hosted zone（每月 $0.5；重建會換 name server，要回網域註冊商改設定）、ACM 憑證、ECR repository。

這樣做的影響：

- RDS 每次重建都是空的資料庫，練習資料靠 seed 腳本重新建立；migration 本來就會在部署時執行。
- CD（S0-9）推到 `main` 時，正式環境不一定存在。部署前要先檢查 EC2 是否在執行，不在就略過部署，而不是讓 workflow 失敗。
- 切片在本機可以完整操作、CI 通過就算完成；正式環境在切片 1 到 6 完成後再做（見 roadmap）。
- 預算警示維持 US$10 / 20 / 30：常駐時每月會超過 $30，正好提醒「有東西忘了拆」。

開始有餐廳實際使用時，正式環境改為常駐，並重新評估 Savings Plans（約省 30%）與預算門檻。

### 考慮過的替代方案（2026-12）

- **Google Cloud Run + Neon**：有台灣 region、沒流量時不收費，但 SSE 長連線會讓實例一直計費，很快超過免費額度。
- **Oracle Cloud 永久免費 ARM VM + Cloudflare**：最接近這份 ADR 的架構，但閒置 7 天可能被回收，2026 年也有報導指出免費額度被砍半（Oracle 未公開說明）；而且練不到 AWS。
- **Cloudflare（Workers + Containers）+ Neon**：常駐每月約 US$7–30，比台北 AWS 常駐便宜，但 Go API 需要每月 $5 起的付費方案，無法免費，也比「用完就拆」貴。Cloudflare 沒有 PostgreSQL（D1 是 SQLite，沒有 RLS），要外接資料庫；Neon 最近的 region 在新加坡，顧客資料會離開台灣，而且練不到 VPC、IAM、RDS。需要常駐時可以重新評估。
- **Vercel Hobby**：條款限定非商業用途，Point Pro 是收費的 SaaS；也只能放 Next.js。

## 2026-12 修訂：CloudFront 用 VPC origin 連到主機

取代開頭「CloudFront 到 origin 之間也走 HTTPS」的部分。CloudFront 從 VPC 內部用 HTTP 連到主機，主機的安全群組只接受 CloudFront，網際網路上沒有任何 port 是開的。

原本的做法要讓主機對外開 443，並由 Caddy 申請憑證。CloudFront 會轉送原本的網域，所以那張憑證必須是萬用憑證，要用 DNS 驗證，得自己編譯含 Route 53 外掛的 Caddy；而且主機常常拆掉重建，每次都要重新申請，很容易碰到 Let's Encrypt 的次數上限。

- **已知的不確定**：AWS 文件描述的是放在私有子網路的主機，我們的主機在公有子網路（為了省 NAT Gateway）。第一次套用時要確認可行；不行的話，改成只對 CloudFront 的 IP 範圍開放，並用自訂標頭確認來源。
- **圖片有自己的 distribution**（`cdn.{網域}`），和 S3 一起放在常駐的 `persistent/`。使用者上傳的檔案和後台在不同網域。
- **網站的 distribution 在 `prod/`**，跟著主機一起建立與拆除。
- **環境變數由擁有資源的那一層寫進 SSM**，主機部署時讀取整個路徑。密碼用 write-only 參數寫入，不會留在 Terraform state；例外是 Cognito 的 client secret，它本來就是 state 裡的屬性。
- **沒有設定網域就不部署**：GitHub 變數 `DOMAIN` 是整個部署流程的開關。
