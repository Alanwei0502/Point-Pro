output "region" {
  description = "資源所在的 region。CloudShell 開在東京，下 aws 指令時要指定這個值。"
  value       = var.region
}

output "instance_id" {
  description = "EC2 的 ID，用 aws ssm start-session --target 連進去。"
  value       = aws_instance.app.id
}

output "db_address" {
  description = "RDS 的主機名稱，只有 EC2 連得到。"
  value       = aws_db_instance.main.address
}

output "db_name" {
  description = "資料庫名稱。"
  value       = aws_db_instance.main.db_name
}

output "db_username" {
  description = "資料庫主帳號。"
  value       = aws_db_instance.main.username
}

output "db_password_parameter" {
  description = "主密碼在 SSM Parameter Store 的名稱（不是密碼本身）。"
  value       = aws_ssm_parameter.db_password.name
}
