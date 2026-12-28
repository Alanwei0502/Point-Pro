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
