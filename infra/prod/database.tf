# RDS PostgreSQL，放在私有子網路。
#
# 學習階段用完就拆（ADR-0007），所以沒有備份、可以直接刪除。
# 開始有餐廳實際使用時，下面標「常駐時」的設定都要改。

# 主密碼的流程，全程不會寫進 state 或 plan：
#
#   random_password（ephemeral）──► SSM Parameter Store ──► ephemeral 讀回來 ──► RDS
#
# RDS 用的一定是從 SSM 讀回來的值。如果兩邊都直接用 random_password，
# 之後只重建其中一邊時會各拿到不同的密碼，因為 ephemeral 每次執行都會重新產生。

ephemeral "random_password" "db" {
  length  = 32
  special = false # 只用英文與數字，之後放進 DATABASE_URL 不用跳脫
}

resource "aws_ssm_parameter" "db_password" {
  name        = "/point-pro/prod/database/master-password"
  description = "RDS master password"
  type        = "SecureString"

  # _wo 是 write-only：只在 version 改變時寫入，不會存進 state。
  value_wo         = ephemeral.random_password.db.result
  value_wo_version = var.db_password_version
}

ephemeral "aws_ssm_parameter" "db_password" {
  arn = aws_ssm_parameter.db_password.arn
}

resource "aws_db_subnet_group" "main" {
  name        = "point-pro-prod"
  description = "Private subnets for RDS"
  subnet_ids  = aws_subnet.private[*].id
}

resource "aws_db_instance" "main" {
  identifier     = "point-pro-prod"
  engine         = "postgres"
  engine_version = "18"           # 只指定主要版本，和本機的 docker-compose.yml 一致；小版本由 AWS 更新
  instance_class = "db.t4g.micro" # 2 vCPU（ARM）、1 GB 記憶體

  storage_type      = "gp3"
  allocated_storage = 20 # gp3 的最小值（GB）
  storage_encrypted = true

  db_name = "pointpro"
  # 主帳號只用來跑 migration 與管理。API 要用另外建立、不擁有資料表的角色，RLS 才會生效（ADR-0008）。
  username            = "pointpro_admin"
  password_wo         = ephemeral.aws_ssm_parameter.db_password.value
  password_wo_version = aws_ssm_parameter.db_password.value_wo_version

  db_subnet_group_name   = aws_db_subnet_group.main.name
  vpc_security_group_ids = [aws_security_group.db.id]
  availability_zone      = local.azs[0] # 和 EC2 同一個 AZ：延遲最低，也沒有跨 AZ 的流量費
  publicly_accessible    = false

  multi_az                = false
  backup_retention_period = 0     # 常駐時：至少 7 天
  skip_final_snapshot     = true  # 常駐時：false，並設定 final_snapshot_identifier
  deletion_protection     = false # 常駐時：true
  apply_immediately       = true  # 常駐時：false，變更留到維護時段
}
