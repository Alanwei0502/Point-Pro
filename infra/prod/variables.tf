variable "account_id" {
  description = "Point Pro 使用的 AWS 帳號 ID。provider 只允許對這個帳號執行。"
  type        = string
  default     = "662904412248"
}

variable "region" {
  description = "主要的 AWS region（台北）。"
  type        = string
  default     = "ap-east-2"
}

variable "vpc_cidr" {
  description = "VPC 的私有 IP 範圍。每個子網路從裡面切一塊 /24（256 個 IP）。"
  type        = string
  default     = "10.0.0.0/16"
}

variable "db_password_version" {
  description = "要更換資料庫主密碼時把這個數字加 1 再 apply，會產生新密碼並同時更新 SSM 與 RDS。"
  type        = number
  default     = 1
}

variable "alert_email" {
  description = "收告警信的信箱。沒有設定時只有告警狀態，不寄信。"
  type        = string
  default     = null
}

variable "domain" {
  description = "Point Pro 的主網域，例如 pointpro.example。要先在 Route 53 註冊，註冊時會自動建立 hosted zone。"
  type        = string

  validation {
    condition     = can(regex("^[a-z0-9-]+(\\.[a-z0-9-]+)+$", var.domain))
    error_message = "domain 只填網域本身，不要有 https:// 或斜線。"
  }
}

variable "line_pay_url" {
  description = "LINE Pay API 的網址。預設是測試用的 sandbox，正式收款改成 https://api-pay.line.me。"
  type        = string
  default     = "https://sandbox-api-pay.line.me"
}
