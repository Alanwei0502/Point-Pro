output "ecr_repository_urls" {
  description = "推送與拉取映像檔用的網址（api、web）。"
  value       = { for name, repo in aws_ecr_repository.app : name => repo.repository_url }
}

output "oidc_issuer" {
  description = "API 與前端的 OIDC_ISSUER。"
  value       = "https://${aws_cognito_user_pool.main.endpoint}"
}

output "oidc_client_id" {
  description = "API 與前端的 OIDC_CLIENT_ID。"
  value       = aws_cognito_user_pool_client.web.id
}

output "image_bucket" {
  description = "API 的 IMAGE_BUCKET。"
  value       = aws_s3_bucket.images.bucket
}

# 不輸出 client secret；部署時由 aws cognito-idp describe-user-pool-client 讀出來存進 SSM。
