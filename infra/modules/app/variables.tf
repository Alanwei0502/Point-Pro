variable "environment" {
  description = "環境的名稱：qa 或 prod。會出現在每個資源的名稱與 SSM 的路徑。"
  type        = string

  validation {
    condition     = contains(["qa", "prod"], var.environment)
    error_message = "environment 必須是 qa 或 prod。"
  }
}

variable "account_id" {
  description = "Takotable 使用的 AWS 帳號 ID。"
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

variable "keep_data" {
  description = "資料庫要不要備份並防止刪除。"
  type        = bool
}

variable "demo" {
  description = "測試用的環境：可以建立示範資料，也不讓搜尋引擎收錄。"
  type        = bool
}

variable "line_pay_url" {
  description = "LINE Pay API 的網址，正式與 sandbox 不同。"
  type        = string
}

variable "alert_email" {
  description = "收告警信的信箱。沒有設定時只有告警狀態，不寄信。"
  type        = string
  default     = null
}

variable "vpc_cidr" {
  description = "VPC 的私有 IP 範圍。每個子網路從裡面切一塊 /24（256 個 IP）。各環境的 VPC 互不相連，可以用同一段。"
  type        = string
  default     = "10.0.0.0/16"
}

variable "db_password_version" {
  description = "要更換資料庫主密碼時把這個數字加 1 再 apply，會產生新密碼並同時更新 SSM 與 RDS。"
  type        = number
  default     = 1
}
