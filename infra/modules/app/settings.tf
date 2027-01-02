# 應用程式的環境變數，部署時由主機從 SSM 讀取（說明見 modules/persistent/settings.tf）。

locals {
  mail_from = "no-reply@${var.domain}"

  settings = merge({
    "api/AWS_REGION"   = var.region
    "api/SITE_URL"     = "https://${var.domain}"
    "api/MAIL_FROM"    = local.mail_from
    "api/LINE_PAY_URL" = var.line_pay_url
    "api/STRIPE_URL"   = "https://api.stripe.com"
    "web/ROOT_DOMAIN"  = var.domain
    "web/APP_URL"      = "https://app.${var.domain}"
    }, var.demo ? {
    "api/ALLOW_SEED" = "true" # 允許建立示範資料（infra/deploy/seed.sh）
    "web/NOINDEX"    = "true" # 不讓搜尋引擎收錄測試用的網站
  } : {})

  # sslmode=require：連線一定加密，但不核對憑證。資料庫只有這台主機連得到。
  db_url = "@${aws_db_instance.main.address}:5432/${aws_db_instance.main.db_name}?sslmode=require"

  # migrate 用資料表擁有者執行，並設定 takotable_app 的密碼；API 只用 takotable_app，RLS 才會生效。
  # 值都含有密碼，用 write-only 寫入，不會留在 state。
  secrets = {
    "api/DATABASE_URL"              = "postgres://takotable_app:${ephemeral.aws_ssm_parameter.app_password.value}${local.db_url}"
    "migrate/MIGRATE_DATABASE_URL"  = "postgres://${aws_db_instance.main.username}:${ephemeral.aws_ssm_parameter.db_password.value}${local.db_url}"
    "migrate/APP_DATABASE_PASSWORD" = ephemeral.aws_ssm_parameter.app_password.value
  }
}

resource "aws_ssm_parameter" "settings" {
  for_each = local.settings

  name  = "/takotable/${var.environment}/${each.key}"
  type  = "String"
  value = each.value
}

resource "aws_ssm_parameter" "secrets" {
  for_each = toset(["api/DATABASE_URL", "migrate/MIGRATE_DATABASE_URL", "migrate/APP_DATABASE_PASSWORD"])

  name             = "/takotable/${var.environment}/${each.key}"
  type             = "SecureString"
  value_wo         = local.secrets[each.key]
  value_wo_version = var.db_password_version
}

# takotable_app 的密碼，和主密碼一樣先存進 SSM 再讀回來用（原因見 database.tf）。
ephemeral "random_password" "app" {
  length  = 32
  special = false
}

resource "aws_ssm_parameter" "app_password" {
  name             = "/takotable/${var.environment}/database/app-password"
  type             = "SecureString"
  value_wo         = ephemeral.random_password.app.result
  value_wo_version = var.db_password_version
}

ephemeral "aws_ssm_parameter" "app_password" {
  arn = aws_ssm_parameter.app_password.arn
}

# 加密 LINE Pay 密鑰用的金鑰，32 bytes 的 base64。
# 和資料庫放在同一層：資料庫拆掉時，用它加密的資料也一起消失。version 不要改，改了舊的密鑰就解不開。
ephemeral "random_password" "secret_key" {
  length  = 32
  special = false
}

resource "aws_ssm_parameter" "secret_key" {
  name             = "/takotable/${var.environment}/api/SECRET_KEY"
  type             = "SecureString"
  value_wo         = base64encode(ephemeral.random_password.secret_key.result)
  value_wo_version = 1
}
