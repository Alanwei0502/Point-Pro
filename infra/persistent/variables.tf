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

variable "cognito_domain_prefix" {
  description = "Cognito 登入頁網域的前綴，在同一個 region 內不能和別人重複。"
  type        = string
  default     = "point-pro-auth"
}

variable "app_urls" {
  description = "後台的網址，結尾不要有斜線。除了 localhost，Cognito 都要求 HTTPS。"
  type        = list(string)
  # 還沒有網域。本機平常用 devidp；要在本機接真的 Cognito 測試時用 http://localhost:3000。
  default = ["http://localhost:3000"]
}
