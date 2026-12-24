# infra

用 Terraform 管理的 AWS 基礎設施（部署架構見 [ADR-0007](../docs/adr/0007-ec2-compose-and-rds-deployment.md)）。

> Terraform 的部分由 [S0-6](https://github.com/Alanwei0502/Point-Pro/issues/26)、[S0-7](https://github.com/Alanwei0502/Point-Pro/issues/27)、[S0-8](https://github.com/Alanwei0502/Point-Pro/issues/28) 逐步建立。

## 結構

```
infra/
├── local/       # 本機開發環境（make dev）用的 Caddyfile；docker-compose.yml 在 repo 根目錄
├── bootstrap/   # 只跑一次：Terraform state 用的 S3 bucket、預算警示、GitHub Actions OIDC role（見 bootstrap/README.md）
└── prod/        # 正式環境（S0-7、S0-8）：VPC、EC2、RDS、ECR、Route 53、ACM、CloudFront
```

`bootstrap/` 要先建好，`prod/` 的 state 才有地方放，所以兩者分開。

## 費用：正式環境用完就拆

region 是 `ap-east-2`（台北）。正式環境常駐一個月約 US$42，所以在有真正的餐廳使用之前**不常駐**（[ADR-0007 的 2026-12 修訂](../docs/adr/0007-ec2-compose-and-rds-deployment.md)）：

| 類別 | 資源 | 做法 |
|---|---|---|
| 按小時計費 | VPC、EC2、公有 IPv4、RDS（整組每小時約 US$0.05） | 練習或驗證時才建立，用完就 `terraform destroy` |
| 免費或幾乎免費、重建麻煩 | `bootstrap/` 全部、Route 53 hosted zone、ACM 憑證、ECR | 常駐 |

S0-7 會把這兩類拆成不同的 Terraform 目錄，並提供 `make infra-up` / `make infra-down`。
預算警示（US$10 / 20 / 30）收到信時，先確認是不是有東西忘了拆。

`terraform plan` 與 `apply` 在 AWS CloudShell 執行，自己的電腦不用安裝 AWS CLI，也不用存憑證（步驟見 [bootstrap/README.md](bootstrap/README.md#二開啟-cloudshell)）。
`make lint-infra` 只檢查格式與語法，不需要 AWS 憑證，CI 也會跑。
