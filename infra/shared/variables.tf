variable "account_id" {
  description = "Takotable 使用的 AWS 帳號 ID。provider 只允許對這個帳號執行。"
  type        = string
  default     = "662904412248"
}

variable "region" {
  description = "主要的 AWS region（台北）。"
  type        = string
  default     = "ap-east-2"
}

variable "domain" {
  description = "Takotable 的主網域，例如 takotable.example。要先在 Route 53 註冊，註冊時會自動建立 hosted zone。"
  type        = string

  validation {
    condition     = can(regex("^[a-z0-9-]+(\\.[a-z0-9-]+)+$", var.domain))
    error_message = "domain 只填網域本身，不要有 https:// 或斜線。"
  }
}
