# 確認兩個環境互相隔離。只執行 plan，不連 AWS、不需要憑證：make lint-infra 會執行。

provider "aws" {
  region                      = "ap-east-2"
  access_key                  = "test"
  secret_key                  = "test"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

# 需要連到 AWS 才查得到的資料，用固定的值代替。
override_data {
  target = data.aws_route53_zone.main
  values = { zone_id = "Z123" }
}
override_data {
  target = data.aws_acm_certificate.main
  values = { arn = "arn:aws:acm:us-east-1:123456789012:certificate/test" }
}
override_data {
  target = data.aws_availability_zones.available
  values = { names = ["ap-east-2a", "ap-east-2b", "ap-east-2c"] }
}
override_data {
  target = data.aws_ssm_parameter.al2023_arm64
  values = { insecure_value = "ami-12345678" }
}

variables {
  account_id   = "123456789012"
  region       = "ap-east-2"
  root_domain  = "takotable.test"
  line_pay_url = "https://linepay.test"
}

run "qa" {
  command = plan

  variables {
    environment = "qa"
    domain      = "qa.takotable.test"
    keep_data   = false
    demo        = true
  }

  assert {
    condition = contains([
      for s in jsondecode(data.aws_iam_policy_document.app_settings.json).Statement :
      try(s.NotResource, "") if s.Effect == "Deny" && contains(s.Action, "ssm:GetParameter")
    ], "arn:aws:ssm:ap-east-2:123456789012:parameter/takotable/qa/*")
    error_message = "QA 的主機只能讀 QA 的參數，不能讀到 prod 的密碼。"
  }

  assert {
    condition     = strcontains(data.aws_iam_policy_document.app_images.json, ":::takotable-qa-images-") && !strcontains(data.aws_iam_policy_document.app_images.json, "prod")
    error_message = "QA 的主機只能改 QA 的圖片。"
  }

  assert {
    condition     = strcontains(data.aws_iam_policy_document.app_mail.json, "no-reply@qa.takotable.test")
    error_message = "QA 的主機只能用 QA 的寄件人。"
  }

  assert {
    condition     = jsondecode(data.aws_iam_policy_document.app_logins.json).Statement[0].Condition.StringEquals["aws:ResourceTag/Environment"] == "qa"
    error_message = "QA 的主機只能刪除 QA 的登入帳號。"
  }

  assert {
    condition     = aws_instance.app.tags.Name == "takotable-qa-app"
    error_message = "部署時用這個名稱找主機（.github/workflows/deploy.yml）。"
  }

  assert {
    condition     = toset(aws_cloudfront_distribution.app.aliases) == toset(["qa.takotable.test", "*.qa.takotable.test"])
    error_message = "QA 只能使用 qa. 底下的網域。"
  }

  assert {
    condition     = !aws_db_instance.main.deletion_protection && aws_db_instance.main.skip_final_snapshot
    error_message = "QA 用完就拆，資料庫要能直接刪除。"
  }

  assert {
    condition     = aws_ssm_parameter.settings["api/ALLOW_SEED"].value == "true" && aws_ssm_parameter.settings["web/NOINDEX"].value == "true"
    error_message = "QA 可以建立示範資料，也不讓搜尋引擎收錄。"
  }
}

run "prod" {
  command = plan

  variables {
    environment = "prod"
    domain      = "takotable.test"
    keep_data   = true
    demo        = false
  }

  assert {
    condition     = aws_db_instance.main.deletion_protection && aws_db_instance.main.backup_retention_period >= 7 && !aws_db_instance.main.skip_final_snapshot
    error_message = "prod 的資料庫要備份，也不能直接刪除。"
  }

  assert {
    condition     = !contains(keys(aws_ssm_parameter.settings), "api/ALLOW_SEED") && !contains(keys(aws_ssm_parameter.settings), "web/NOINDEX")
    error_message = "prod 不能建立示範資料，而且要讓搜尋引擎收錄。"
  }

  assert {
    condition     = aws_cloudwatch_metric_alarm.not_ready.namespace != run.qa.metric_namespace && aws_cloudwatch_metric_alarm.not_ready.namespace == aws_cloudwatch_log_metric_filter.ready.metric_transformation[0].namespace
    error_message = "兩個環境的告警要分開計算，QA 正常時不能蓋掉 prod 的故障。"
  }
  assert {
    condition = (
      aws_cloudwatch_metric_alarm.db_storage.metric_name == "FreeStorageSpace" &&
      aws_cloudwatch_metric_alarm.db_storage.dimensions["DBInstanceIdentifier"] == aws_db_instance.main.identifier &&
      aws_cloudwatch_metric_alarm.db_storage.threshold >= aws_db_instance.main.allocated_storage * 1000000000 * 0.2
    )
    error_message = "資料庫的硬碟剩下兩成以前就要告警，滿了會整個停擺。"
  }
}
