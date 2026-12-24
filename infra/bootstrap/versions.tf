terraform {
  # 1.10 起 S3 backend 支援原生鎖定（use_lockfile），不需要另外建 DynamoDB 表。
  required_version = ">= 1.13, < 2.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.75"
    }
  }
}

provider "aws" {
  region = var.region

  # 只允許對 Point Pro 的帳號執行。萬一在有其他 AWS 帳號憑證的環境執行，
  # Terraform 會直接報錯，而不是把資源建到錯的帳號裡。
  allowed_account_ids = [var.account_id]

  # 每個資源都會自動加上這些 tag，在帳單與 Console 裡可以篩出 Point Pro 的資源。
  default_tags {
    tags = {
      Project   = "point-pro"
      Stack     = "bootstrap"
      ManagedBy = "terraform"
    }
  }
}
