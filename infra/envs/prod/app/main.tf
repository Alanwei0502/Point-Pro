# prod 按小時計費的部分：VPC、EC2、RDS、CloudFront 與告警。有餐廳使用時才建立，建立後常駐。
terraform {
  # 1.11 起支援 write-only 參數（password_wo、value_wo），密碼不會寫進 state。
  required_version = ">= 1.13, < 2.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.75"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.7"
    }
  }

  # 各參數的說明見 infra/bootstrap/backend.tf。
  backend "s3" {
    bucket                 = "point-pro-tfstate-662904412248"
    key                    = "envs/prod/app/terraform.tfstate"
    region                 = "ap-east-2"
    encrypt                = true
    use_lockfile           = true
    skip_region_validation = true
    allowed_account_ids    = ["662904412248"]
  }
}

locals {
  environment = "prod"
  account_id  = "662904412248"
  region      = "ap-east-2"
}

provider "aws" {
  region = local.region

  # 只允許對 Takotable 的帳號執行，避免把資源建到別的帳號。
  allowed_account_ids = [local.account_id]

  # Environment 不只是標示：部署的權限用它判斷能不能對主機執行指令（modules/persistent/deploy_role.tf）。
  default_tags {
    tags = {
      Project     = "takotable"
      Environment = local.environment
      Stack       = "app"
      ManagedBy   = "terraform"
    }
  }
}

variable "domain" {
  description = "在 Route 53 註冊的網域，例如 takotable.example。兩個環境填同一個。"
  type        = string

  validation {
    condition     = can(regex("^[a-z0-9-]+(\\.[a-z0-9-]+)+$", var.domain))
    error_message = "domain 只填網域本身，不要有 https:// 或斜線。"
  }
}

variable "alert_email" {
  description = "收告警信的信箱，不寫在公開的 repo。沒有設定時只有告警狀態，不寄信。"
  type        = string
  default     = null
}

module "app" {
  source = "../../../modules/app"

  environment = local.environment
  account_id  = local.account_id
  region      = local.region
  root_domain = var.domain
  domain      = var.domain

  keep_data    = true
  demo         = false
  line_pay_url = "https://api-pay.line.me"
  alert_email  = var.alert_email
}

# infra/deploy 的腳本會讀取。
output "instance_id" {
  description = "EC2 的 ID，用 aws ssm start-session --target 連進去。"
  value       = module.app.instance_id
}

output "db" {
  description = "資料庫的位址、名稱、主帳號，以及主密碼在 SSM Parameter Store 的名稱（不是密碼本身）。"
  value       = module.app.db
}
