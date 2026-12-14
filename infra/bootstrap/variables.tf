variable "account_id" {
  description = "Point Pro 使用的 AWS 帳號 ID。provider 只允許對這個帳號執行。"
  type        = string
  default     = "662904412248"
}

variable "region" {
  description = "主要的 AWS region。之後 prod/ 的 EC2、RDS 也會放在這裡。"
  type        = string
  default     = "ap-northeast-1"
}

variable "github_repository" {
  description = "可以透過 OIDC 取得 AWS 憑證的 GitHub repo（owner/name）。"
  type        = string
  default     = "Alanwei0502/Point-Pro"
}

variable "budget_alert_email" {
  description = "預算警示寄到哪個 email。放在不進版控的 terraform.tfvars，不寫進 repo。"
  type        = string

  validation {
    condition     = can(regex("^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$", var.budget_alert_email))
    error_message = "budget_alert_email 必須是 email 格式。"
  }
}

variable "budget_alert_thresholds_usd" {
  description = "每月實際花費超過這些金額（美元）時各寄一次警示。"
  type        = list(number)
  default     = [10, 20, 30]
}
