# QA 常駐的部分：憑證、Cognito、圖片與部署權限。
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
    key                    = "envs/qa/persistent/terraform.tfstate"
    region                 = "ap-east-2"
    encrypt                = true
    use_lockfile           = true
    skip_region_validation = true
    allowed_account_ids    = ["662904412248"]
  }
}

locals {
  environment = "qa"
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
      Stack       = "persistent"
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

module "persistent" {
  source = "../../../modules/persistent"

  environment = local.environment
  account_id  = local.account_id
  region      = local.region
  root_domain = var.domain
  domain      = "qa.${var.domain}"
}

# infra/deploy/seed.sh 用它找出管理者的帳號。
output "user_pool_id" {
  description = "Cognito 的 user pool。"
  value       = module.persistent.user_pool_id
}
