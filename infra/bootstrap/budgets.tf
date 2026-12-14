# 每月花費警示。實際花費超過 US$10、20、30 時各寄一封信。
# 預算本身不會擋住任何花費，只會通知；收到信要自己去 Cost Explorer 查是什麼在花錢。

resource "aws_budgets_budget" "monthly" {
  name         = "point-pro-monthly"
  budget_type  = "COST"
  time_unit    = "MONTHLY"
  limit_amount = tostring(max(var.budget_alert_thresholds_usd...))
  limit_unit   = "USD"

  dynamic "notification" {
    for_each = var.budget_alert_thresholds_usd

    content {
      comparison_operator        = "GREATER_THAN"
      notification_type          = "ACTUAL"
      threshold                  = notification.value
      threshold_type             = "ABSOLUTE_VALUE"
      subscriber_email_addresses = [var.budget_alert_email]
    }
  }
}
