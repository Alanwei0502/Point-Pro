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

操作 AWS 前先 `export AWS_PROFILE=point-pro` 並 `aws sso login`（設定方式見 [bootstrap/README.md](bootstrap/README.md)）。
`make lint-infra` 只檢查格式與語法，不需要 AWS 憑證，CI 也會跑。
