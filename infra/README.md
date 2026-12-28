# infra

用 Terraform 管理的 AWS 基礎設施（部署架構見 [ADR-0007](../docs/adr/0007-ec2-compose-and-rds-deployment.md)）。

> Terraform 的部分由 [S0-6](https://github.com/Alanwei0502/Point-Pro/issues/26)、[S0-7](https://github.com/Alanwei0502/Point-Pro/issues/27)、[S0-8](https://github.com/Alanwei0502/Point-Pro/issues/28) 逐步建立。

## 結構

```
infra/
├── local/       # 本機開發環境（make dev）用的 Caddyfile；docker-compose.yml 在 repo 根目錄
├── bootstrap/   # 常駐：Terraform state 用的 S3 bucket、預算警示、GitHub Actions OIDC role（見 bootstrap/README.md）
├── persistent/  # 常駐：網域與憑證、ECR、Cognito、SES、圖片（S3 + CloudFront）、部署權限
└── prod/        # 用完就拆：VPC、EC2、RDS、網站的 CloudFront、log 與告警
    └── app/     # 放到主機上的檔案：compose.yml、Caddyfile、up.sh
```

每個目錄有自己的 state，`terraform destroy` 只會影響所在的目錄。`bootstrap/` 要先建好，另外兩個的 state 才有地方放。

```
瀏覽器 ──HTTPS──► CloudFront ──VPC origin──► EC2 t4g.small（Caddy → Go API / Next.js）
                                                │  只接受 CloudFront，用 SSM 管理，不開 SSH
                                                ▼  只有 EC2 能連 5432
                                           RDS PostgreSQL 18 db.t4g.micro（私有子網路）
```

## 費用：正式環境用完就拆

region 是 `ap-east-2`（台北）。正式環境常駐一個月約 US$42，所以在有真正的餐廳使用之前**不常駐**（[ADR-0007 的 2026-12 修訂](../docs/adr/0007-ec2-compose-and-rds-deployment.md)）：

| 類別 | 資源 | 做法 |
|---|---|---|
| 按小時計費 | `prod/`：EC2、公有 IPv4、RDS（整組每小時約 US$0.05） | 練習或驗證時才建立，用完就拆 |
| 免費或幾乎免費、重建麻煩 | `bootstrap/`、`persistent/` | 常駐 |

預算警示（US$10 / 20 / 30）收到信時，先確認是不是有東西忘了拆。

## 第一次上線

`persistent/` 與 `prod/` 都需要網域，所以要先有網域。標 💰 的步驟會花錢。

1. 💰 在 Route 53 主控台註冊網域（按年收費，依字尾不同；hosted zone 每月 US$0.5）。
2. 在 CloudShell 設定網域，之後的指令都會用到：

   ```bash
   echo 'export TF_VAR_domain=你的網域' >> ~/.bashrc && source ~/.bashrc
   ```

3. 建立 `persistent/`（見下方）。憑證要等 DNS 驗證，通常幾分鐘。
4. 💰 `make infra-up` 建立 `prod/`，再用 `make infra-check` 檢查。
5. 在 GitHub 的 Settings → Secrets and variables → Actions → Variables 新增 `DOMAIN`，值是你的網域。沒有這個變數時不會部署。
6. Actions → **Deploy** → Run workflow，第一次部署。之後合併到 `main` 就會自動更新。

選用的設定：

| 功能 | 要做什麼 |
|---|---|
| 寄信給任何人 | 新帳號只能寄給驗證過的 email；在 SES 主控台申請 production access |
| 訂閱 | 在 Parameter Store 把 `/point-pro/prod/api/STRIPE_*` 換成真的值，webhook 網址是 `https://app.{網域}/api/webhooks/stripe`，再執行一次 Deploy |
| 正式的 LINE Pay | `TF_VAR_line_pay_url=https://api-pay.line.me`（預設是 sandbox） |
| 告警信 | `TF_VAR_alert_email` 設成收件人，AWS 會先寄確認信 |

## 部署

`main` 的 CI 通過後，[`deploy.yml`](../.github/workflows/deploy.yml) 依序：找出執行中的主機（沒有就略過）→ 建置映像檔並推到 ECR → 透過 SSM 在主機上執行 [`up.sh`](prod/app/up.sh)（讀設定、跑 migration、換上新版本、檢查）→ 從外面檢查網站。切換時會有幾秒連不上。

- **新增環境變數**：在擁有那個資源的目錄（`persistent/settings.tf` 或 `prod/settings.tf`）加一行，apply 之後重新部署。
- **退回舊版本**：手動執行 Deploy，填入舊的 commit SHA。資料庫不會退回，所以 migration 要讓舊程式也能執行。

## 操作正式環境

都在 AWS CloudShell 執行，自己的電腦不用安裝 AWS CLI，也不用存憑證。先照 [bootstrap/README.md](bootstrap/README.md#二開啟-cloudshell) 開啟 CloudShell，接著在 `~/point-pro`：

| 指令 | 做什麼 |
|---|---|
| `make infra-up` | 建立 `prod/`，約 5–10 分鐘（大多在等 RDS）。列出變更後輸入 `yes` 才會執行 |
| `make infra-check` | 確認 SSM 連得到 EC2、Docker 裝好了、EC2 連得到 RDS |
| `make infra-down` | 拆掉 `prod/`。**資料庫的資料會一起刪除，沒有備份** |

CloudShell 閒置約 20–30 分鐘會中斷，`infra-up` 與 `infra-down` 執行時不要離開。中斷了就重新執行同一個指令，Terraform 會從 state 接著做完；
如果顯示 state 被鎖住（`Error acquiring the state lock`），確認沒有其他人在執行之後，用 `terraform -chdir=infra/prod force-unlock <Lock ID>` 解鎖。

連進 EC2 的終端機（在 CloudShell 執行，`--region` 不能省略，因為 CloudShell 開在東京）：

```bash
aws ssm start-session --region ap-east-2 --target "$(terraform -chdir=infra/prod output -raw instance_id)"
```

`persistent/` 只需要建立一次，之後改了設定才再執行：

```bash
terraform -chdir=infra/persistent init
terraform -chdir=infra/persistent apply
```

資料庫主密碼由 Terraform 產生，只存在 SSM Parameter Store 的 `/point-pro/prod/database/master-password`，不會出現在 state 裡。
要更換時把 `prod/variables.tf` 的 `db_password_version` 加 1 再 apply。

`make lint-infra` 只檢查格式與語法，不需要 AWS 憑證，CI 也會跑。
