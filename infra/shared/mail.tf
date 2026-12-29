# 寄信網域，兩個環境共用：驗證主網域之後，它的子網域（QA 的 no-reply@qa.{網域}）也可以寄信。

data "aws_route53_zone" "main" {
  name = var.domain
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
