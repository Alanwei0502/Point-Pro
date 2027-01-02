# API 與前端的環境變數，存在 SSM Parameter Store 的 /takotable/{環境}/{api,web}/{名稱}。
# 部署時主機讀出整個路徑，原封不動變成容器的環境變數（infra/deploy/host/up.sh）。
#
# 每一層只寫自己建立的資源：這裡是登入、圖片與外部服務的密鑰，
# 資料庫與網址在 modules/app/settings.tf。

locals {
  settings = {
    "api/OIDC_ISSUER"    = "https://${aws_cognito_user_pool.main.endpoint}"
    "api/OIDC_CLIENT_ID" = aws_cognito_user_pool_client.web.id
    "api/IMAGE_BUCKET"   = aws_s3_bucket.images.bucket
    "api/IMAGE_BASE_URL" = "https://cdn.${var.domain}"
    "web/OIDC_ISSUER"    = "https://${aws_cognito_user_pool.main.endpoint}"
    "web/OIDC_CLIENT_ID" = aws_cognito_user_pool_client.web.id
    # 網頁的 Content-Security-Policy 只允許這兩個網域：讀取圖片，以及 API 簽發的上傳網址。
    "web/IMAGE_ORIGIN"  = "https://cdn.${var.domain}"
    "web/UPLOAD_ORIGIN" = "https://${aws_s3_bucket.images.bucket_regional_domain_name}"
  }

  # 要到外部服務申請之後才有的值，見下方。
  manual_secrets = ["STRIPE_SECRET_KEY", "STRIPE_WEBHOOK_SECRET", "STRIPE_PRICE_ID"]
}

resource "aws_ssm_parameter" "settings" {
  for_each = local.settings

  name  = "/takotable/${var.environment}/${each.key}"
  type  = "String"
  value = each.value
}

# 這個 secret 本來就會留在 state（client 資源的屬性），state 的 bucket 有加密也不公開。
resource "aws_ssm_parameter" "oidc_client_secret" {
  name  = "/takotable/${var.environment}/web/OIDC_CLIENT_SECRET"
  type  = "SecureString"
  value = aws_cognito_user_pool_client.web.client_secret
}

# 先放隨機的值，API 才能啟動；訂閱功能要換成真的值才能用。
# 在 Parameter Store 主控台直接修改，不要寫進 repo。Terraform 只在建立時寫入，不會蓋掉。
ephemeral "random_password" "placeholder" {
  length  = 32
  special = false
}

resource "aws_ssm_parameter" "manual_secrets" {
  for_each = toset(local.manual_secrets)

  name             = "/takotable/${var.environment}/api/${each.key}"
  type             = "SecureString"
  value_wo         = ephemeral.random_password.placeholder.result
  value_wo_version = 1
}
