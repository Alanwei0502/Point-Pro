output "ecr_repository_urls" {
  description = "推送與拉取映像檔用的網址（api、web、seed）。"
  value       = { for name, repo in aws_ecr_repository.app : name => repo.repository_url }
}
