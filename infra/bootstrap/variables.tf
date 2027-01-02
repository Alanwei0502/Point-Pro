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

variable "github_repository" {
  description = "可以透過 OIDC 取得 AWS 憑證的 GitHub repo（owner/name）。"
  type        = string
  default     = "Alanwei0502/takotable"
}

# 2026-07-15 之後改名的 repo，GitHub 會在 sub 裡加上擁有者與 repo 的 ID，
# 這樣別人就算之後拿到同樣的名稱，也不能冒用。查詢目前的格式：
#   gh api repos/Alanwei0502/takotable/actions/oidc/customization/sub
variable "github_oidc_repository" {
  description = "同一個 repo 在 OIDC 的 sub 裡的寫法（owner@owner_id/name@repo_id）。repo 改名時要和 github_repository 一起改。"
  type        = string
  default     = "Alanwei0502@63702945/takotable@801666162"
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
