terraform {
  # 1.11 起支援 write-only 參數（database.tf 的 password_wo），密碼不會寫進 state。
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
}

provider "aws" {
  region = var.region

  # 只允許對 Point Pro 的帳號執行，避免把資源建到別的帳號。
  allowed_account_ids = [var.account_id]

  default_tags {
    tags = {
      Project   = "point-pro"
      Stack     = "prod"
      ManagedBy = "terraform"
    }
  }
}
