# log 與告警（切片 9）。log 由主機的 Docker（awslogs driver）直接送到 CloudWatch。

resource "aws_cloudwatch_log_group" "app" {
  name              = "/point-pro/prod"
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
  name = "point-pro-prod-alerts"
}

# 收件人不寫在公開的 repo：apply 時用 TF_VAR_alert_email 提供。AWS 會先寄確認信。
resource "aws_sns_topic_subscription" "alerts" {
  count = var.alert_email == null ? 0 : 1

  topic_arn = aws_sns_topic.alerts.arn
  protocol  = "email"
  endpoint  = var.alert_email
}

# API 的 log 是 JSON，level 是 ERROR 的都算：500 回應、付款或寄信失敗。
resource "aws_cloudwatch_log_metric_filter" "errors" {
  name           = "point-pro-prod-errors"
  log_group_name = aws_cloudwatch_log_group.app.name
  pattern        = "{ $.level = \"ERROR\" }"

  metric_transformation {
    namespace = "PointPro"
    name      = "Errors"
    value     = "1"
  }
}

resource "aws_cloudwatch_metric_alarm" "errors" {
  alarm_name          = "point-pro-prod-errors"
  alarm_description   = "The API logged several errors. Search the log group for level ERROR and follow the trace_id."
  namespace           = "PointPro"
  metric_name         = "Errors"
  statistic           = "Sum"
  period              = 300
  evaluation_periods  = 1
  threshold           = 3
  comparison_operator = "GreaterThanOrEqualToThreshold"
  treat_missing_data  = "notBreaching" # 沒有錯誤時不會有資料
  alarm_actions       = [aws_sns_topic.alerts.arn]
}

resource "aws_cloudwatch_metric_alarm" "app_down" {
  alarm_name          = "point-pro-prod-app-down"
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
