# infra

用 Terraform 管理的 AWS 基礎設施（部署架構見 [ADR-0007](../docs/adr/0007-ec2-compose-and-rds-deployment.md)）。

> Terraform 的部分由 [S0-6](https://github.com/Alanwei0502/Point-Pro/issues/26)、[S0-7](https://github.com/Alanwei0502/Point-Pro/issues/27)、[S0-8](https://github.com/Alanwei0502/Point-Pro/issues/28) 逐步建立。

## 結構

```
infra/
├── local/       # 本機開發環境（make dev）用的 Caddyfile；docker-compose.yml 在 repo 根目錄
├── bootstrap/   # 常駐：Terraform state 用的 S3 bucket、預算警示、GitHub Actions OIDC role（見 bootstrap/README.md）
├── persistent/  # 常駐：ECR、Cognito、圖片的 S3（S0-8 加上 Route 53、ACM、CloudFront）
└── prod/        # 用完就拆：VPC、EC2、RDS（S0-8 加上 CloudFront）
```

每個目錄有自己的 state，`terraform destroy` 只會影響所在的目錄。`bootstrap/` 要先建好，另外兩個的 state 才有地方放。

```
網際網路 ── internet gateway ── 公有子網路：EC2 t4g.small（Docker）
                                    │  沒有任何連入規則，用 SSM 管理，不開 SSH
                                    ▼  只有 EC2 能連 5432
                               私有子網路 × 2：RDS PostgreSQL 18 db.t4g.micro
```

## 費用：正式環境用完就拆

region 是 `ap-east-2`（台北）。正式環境常駐一個月約 US$42，所以在有真正的餐廳使用之前**不常駐**（[ADR-0007 的 2026-12 修訂](../docs/adr/0007-ec2-compose-and-rds-deployment.md)）：

| 類別 | 資源 | 做法 |
|---|---|---|
| 按小時計費 | `prod/`：EC2、公有 IPv4、RDS（整組每小時約 US$0.05） | 練習或驗證時才建立，用完就拆 |
| 免費或幾乎免費、重建麻煩 | `bootstrap/`、`persistent/` | 常駐 |

預算警示（US$10 / 20 / 30）收到信時，先確認是不是有東西忘了拆。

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
