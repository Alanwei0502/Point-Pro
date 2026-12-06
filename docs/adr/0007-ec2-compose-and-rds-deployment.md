# 部署在單台 EC2（Docker Compose）加 RDS PostgreSQL

對外入口是 CloudFront，掛 ACM 的萬用憑證（`*.pointpro.xxx`）負責 HTTPS 並快取靜態檔；SSE 經過 CloudFront 時每 15 秒送 heartbeat，避免 30 秒閒置被切斷。後方的 Go API、Next.js 與 Caddy（內部反向代理，CloudFront 到 origin 之間也走 HTTPS）以 Docker Compose 跑在一台 EC2 t4g.small 上；資料庫是私有子網路裡的 RDS PostgreSQL db.t4g.micro；映像檔放 ECR，GitHub Actions 透過 SSM 部署；網域與 DNS 用 Route 53，全部以 Terraform 管理。預算是每月約 US$25–35（先用新帳號的 credits），即時推播用 SSE 需要長連線，而這個組合能練到 VPC、IAM、RDS、容器與 CI/CD，成本又最可控。環境只有本機與正式兩個。

## Considered Options

- **ECS Fargate + ALB**：較接近大型團隊做法，但 ALB 固定費用會擠壓預算；同一份容器映像檔日後可以搬過去當延伸練習。
- **Lambda + API Gateway + Aurora Serverless v2**：閒置成本接近零，但與 SSE 長連線不合，且 VPC 內的 Lambda 要連外（LINE Pay、SES）需要 NAT，複雜度與費用都上升。
