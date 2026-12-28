# 網域、HTTPS 憑證與寄件網域。都免費，只有 hosted zone 每月 US$0.5，網域每年另外付費。

locals {
  app_url = "https://app.${var.domain}"
}

# 在 Route 53 註冊網域時會自動建立 hosted zone，這裡只是找出它，不由 Terraform 管理：
# 刪掉重建會換一組 name server，網域就會失效，要回註冊的地方重新設定。
data "aws_route53_zone" "main" {
  name = var.domain
}

# 一張憑證涵蓋首頁、後台與所有品牌的子網域。CloudFront 只接受放在 us-east-1 的憑證。
resource "aws_acm_certificate" "main" {
  region = "us-east-1"

  domain_name               = var.domain
  subject_alternative_names = ["*.${var.domain}"]
  validation_method         = "DNS"

  lifecycle {
    create_before_destroy = true
  }
}

# 用 DNS 紀錄證明網域是我們的。紀錄一直留著，AWS 之後才能自動續約。
resource "aws_route53_record" "certificate" {
  for_each = { for o in aws_acm_certificate.main.domain_validation_options : o.domain_name => o }

  zone_id         = data.aws_route53_zone.main.zone_id
  name            = each.value.resource_record_name
  type            = each.value.resource_record_type
  records         = [each.value.resource_record_value]
  ttl             = 300
  allow_overwrite = true # 主網域與萬用網域的驗證紀錄是同一筆
}

# 等到憑證真的核發，後面的 CloudFront 才能使用。
resource "aws_acm_certificate_validation" "main" {
  region = "us-east-1"

  certificate_arn         = aws_acm_certificate.main.arn
  validation_record_fqdns = [for r in aws_route53_record.certificate : r.fqdn]
}

# 讓 Amazon SES 可以用這個網域寄信。DKIM 簽章讓收信方確認信真的是我們寄的。
# 新帳號只能寄給驗證過的 email（sandbox），要對外寄信得另外在 SES 主控台申請。
resource "aws_sesv2_email_identity" "main" {
  email_identity = var.domain
}

resource "aws_route53_record" "dkim" {
  count = 3 # SES 固定給三組

  zone_id = data.aws_route53_zone.main.zone_id
  name    = "${aws_sesv2_email_identity.main.dkim_signing_attributes[0].tokens[count.index]}._domainkey.${var.domain}"
  type    = "CNAME"
  records = ["${aws_sesv2_email_identity.main.dkim_signing_attributes[0].tokens[count.index]}.dkim.amazonses.com"]
  ttl     = 300
}
