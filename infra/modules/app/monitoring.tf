# log 與告警（切片 9）。log 由主機的 Docker（awslogs driver）直接送到 CloudWatch。

locals {
  # 每個環境各自計算。共用的話，prod 當掉時只要 QA 還正常，告警就不會響。
  metric_namespace = "Takotable/${var.environment}"
}

resource "aws_cloudwatch_log_group" "app" {
  name              = "/takotable/${var.environment}"
  retention_in_days = 14 # 預設是永久保存，會一直累積費用
}

data "aws_iam_policy_document" "app_logs" {
  statement {
    actions   = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["${aws_cloudwatch_log_group.app.arn}:*"]
  }
}

resource "aws_iam_role_policy" "app_logs" {
  name   = "write-logs"
  role   = aws_iam_role.app.name
  policy = data.aws_iam_policy_document.app_logs.json
}

resource "aws_sns_topic" "alerts" {
  name = "takotable-${var.environment}-alerts"
}

# 收件人不寫在公開的 repo：apply 時用 TF_VAR_alert_email 提供。AWS 會先寄確認信。
resource "aws_sns_topic_subscription" "alerts" {
  count = var.alert_email == null ? 0 : 1

  topic_arn = aws_sns_topic.alerts.arn
  protocol  = "email"
  endpoint  = var.alert_email
}

# 三個服務的 log 都是 JSON。API 與網頁的 level 是 ERROR：500 回應、付款或寄信失敗、頁面出錯；
# Caddy 用小寫的 error：連不到 API 或網頁。
resource "aws_cloudwatch_log_metric_filter" "errors" {
  name           = "takotable-${var.environment}-errors"
  log_group_name = aws_cloudwatch_log_group.app.name
  pattern        = "{ $.level = \"ERROR\" || $.level = \"error\" }"

  metric_transformation {
    namespace = local.metric_namespace
    name      = "Errors"
    value     = "1"
  }
}

resource "aws_cloudwatch_metric_alarm" "errors" {
  alarm_name          = "takotable-${var.environment}-errors"
  alarm_description   = "Several errors were logged. Search the log group for level ERROR (or error in the caddy stream) and follow the trace_id."
  namespace           = local.metric_namespace
  metric_name         = "Errors"
  statistic           = "Sum"
  period              = 300
  evaluation_periods  = 1
  threshold           = 5 # API 的一次 500 會記兩筆，網頁再記一筆，所以大約是兩次失敗
  comparison_operator = "GreaterThanOrEqualToThreshold"
  treat_missing_data  = "notBreaching" # 沒有錯誤時不會有資料
  alarm_actions       = [aws_sns_topic.alerts.arn]
}

# 反過來數「正常」的次數：主機上每 30 秒檢查一次網頁、API 與資料庫（infra/deploy/host/compose.yml），成功時 API 會留下紀錄。
# 不管哪裡壞掉、當掉或卡住，結果都是紀錄消失，不必事先想到每一種故障。
# 檢查從主機內部發出，所以 DNS 與 CloudFront 的問題不包含在內。
resource "aws_cloudwatch_log_metric_filter" "ready" {
  name           = "takotable-${var.environment}-ready"
  log_group_name = aws_cloudwatch_log_group.app.name
  pattern        = "{ $.path = \"/readyz\" && $.status = 200 }"

  metric_transformation {
    namespace = local.metric_namespace
    name      = "Ready"
    value     = "1"
  }
}

# 剛建立環境、還沒部署程式之前也會告警，部署完成後自動恢復。
resource "aws_cloudwatch_metric_alarm" "not_ready" {
  alarm_name          = "takotable-${var.environment}-not-ready"
  alarm_description   = "The site, the API or the database has not passed a health check for 5 minutes."
  namespace           = local.metric_namespace
  metric_name         = "Ready"
  statistic           = "Sum"
  period              = 60
  evaluation_periods  = 5
  threshold           = 1
  comparison_operator = "LessThanThreshold"
  treat_missing_data  = "breaching" # 沒有資料就是沒有成功過
  alarm_actions       = [aws_sns_topic.alerts.arn]
}

resource "aws_cloudwatch_metric_alarm" "app_down" {
  alarm_name          = "takotable-${var.environment}-app-down"
  alarm_description   = "The application server failed its EC2 status check."
  namespace           = "AWS/EC2"
  metric_name         = "StatusCheckFailed"
  dimensions          = { InstanceId = aws_instance.app.id }
  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 3
  threshold           = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"
  treat_missing_data  = "breaching"
  alarm_actions       = [aws_sns_topic.alerts.arn]
}

# 資料庫的硬碟滿了，所有寫入都會失敗。主機的硬碟由健康檢查看（infra/deploy/host/compose.yml），快滿時寫進錯誤的 log。
resource "aws_cloudwatch_metric_alarm" "db_storage" {
  alarm_name          = "takotable-${var.environment}-db-storage"
  alarm_description   = "The database is running out of disk space. Increase allocated_storage in infra/modules/app/database.tf."
  namespace           = "AWS/RDS"
  metric_name         = "FreeStorageSpace"
  dimensions          = { DBInstanceIdentifier = aws_db_instance.main.identifier }
  statistic           = "Minimum"
  period              = 300
  evaluation_periods  = 1
  threshold           = aws_db_instance.main.allocated_storage * 1000 * 1000 * 1000 * 0.2 # 剩下兩成，單位是 byte
  comparison_operator = "LessThanThreshold"
  treat_missing_data  = "notBreaching" # 剛建立時還沒有資料；資料庫連不上由 not_ready 告警
  alarm_actions       = [aws_sns_topic.alerts.arn]
}
