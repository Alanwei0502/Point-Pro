output "tfstate_bucket" {
  description = "Terraform state 的 S3 bucket，其他目錄的 backend 用這個名稱。"
  value       = aws_s3_bucket.tfstate.bucket
}

output "github_actions_role_arns" {
  description = "GitHub Actions 用 aws-actions/configure-aws-credentials 的 role-to-assume。"
  value       = { for name, role in aws_iam_role.github_actions : name => role.arn }
}
