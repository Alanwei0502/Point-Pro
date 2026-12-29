variable "environment" {
  description = "環境的名稱：qa 或 prod。會出現在每個資源的名稱與 SSM 的路徑。"
  type        = string

  validation {
    condition     = contains(["qa", "prod"], var.environment)
    error_message = "environment 必須是 qa 或 prod。"
  }
}

variable "account_id" {
  description = "Point Pro 使用的 AWS 帳號 ID。"
  type        = string
}

variable "region" {
  description = "主要的 AWS region。"
  type        = string
}

variable "root_domain" {
  description = "在 Route 53 註冊的網域，用來找 hosted zone。"
  type        = string
}

variable "domain" {
  description = "這個環境的主網域：prod 就是 root_domain，QA 是它的子網域。後台是 app.{domain}。"
  type        = string
}
