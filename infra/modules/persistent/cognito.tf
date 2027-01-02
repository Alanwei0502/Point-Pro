# 後台登入（ADR-0005），每個環境有自己的帳號。每月 10,000 個活躍使用者以內免費，所以放在常駐的這一層：
# 拆掉重建會讓所有人的帳號消失，成員資料裡的 cognito_sub 也會全部對不上。

resource "aws_cognito_user_pool" "main" {
  name = "takotable-${var.environment}"

  # 用 email 當帳號，並且要收驗證信確認。
  username_attributes      = ["email"]
  auto_verified_attributes = ["email"]

  username_configuration {
    case_sensitive = false
  }

  # 開放自行註冊：老闆可以自助開店。註冊後沒有任何權限，直到建立或受邀加入品牌。
  admin_create_user_config {
    allow_admin_create_user_only = false
  }

  password_policy {
    minimum_length                   = 12
    require_lowercase                = true
    require_uppercase                = true
    require_numbers                  = true
    require_symbols                  = false
    temporary_password_validity_days = 7
  }

  # 後台帳號都要用驗證 App（TOTP）。Cognito 不能只對「管理者」強制，
  # 因為角色存在我們自己的資料庫；全部強制最簡單，也不會漏掉之後才升為管理者的人。
  mfa_configuration = "ON"
  software_token_mfa_configuration {
    enabled = true
  }

  account_recovery_setting {
    recovery_mechanism {
      name     = "verified_email"
      priority = 1
    }
  }

  deletion_protection = "ACTIVE"
}

# 登入頁的網址：https://<prefix>.auth.<region>.amazoncognito.com
resource "aws_cognito_user_pool_domain" "main" {
  domain       = "takotable-${var.environment}-auth" # 在同一個 region 內不能和別人重複
  user_pool_id = aws_cognito_user_pool.main.id
}

# Next.js（BFF）使用的 client。secret 只放在伺服器端。
resource "aws_cognito_user_pool_client" "web" {
  name         = "takotable-web"
  user_pool_id = aws_cognito_user_pool.main.id

  generate_secret                      = true
  allowed_oauth_flows_user_pool_client = true
  allowed_oauth_flows                  = ["code"]
  allowed_oauth_scopes                 = ["openid", "email"]
  supported_identity_providers         = ["COGNITO"]

  # 只接受完全相同的網址，不支援萬用字元；所以後台與登入都集中在 app. 這個網域（ADR-0008）。
  callback_urls = ["${local.app_url}/auth/callback"]
  logout_urls   = ["${local.app_url}/"]

  access_token_validity  = 1
  id_token_validity      = 1
  refresh_token_validity = 30
  token_validity_units {
    access_token  = "hours"
    id_token      = "hours"
    refresh_token = "days"
  }

  # 登入失敗時不透露這個 email 有沒有註冊過。
  prevent_user_existence_errors = "ENABLED"
  enable_token_revocation       = true
}

# 平台管理者。這是唯一放在 Cognito 的角色，其他角色都在成員資料表。
resource "aws_cognito_user_group" "platform_admin" {
  name         = "platform-admin"
  description  = "Operates the Takotable platform"
  user_pool_id = aws_cognito_user_pool.main.id
}
