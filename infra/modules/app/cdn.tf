# 對外的入口：
#
#   瀏覽器 ──HTTPS──► CloudFront ──VPC origin──► EC2 的 Caddy（80）──► Go API / Next.js
#
# VPC origin 讓 CloudFront 從 VPC 內部連到主機，主機不用對網際網路開任何 port，
# 也不用自己申請憑證（ADR-0007 的 2026-12 修訂）。

data "aws_route53_zone" "main" {
  name = var.root_domain
}

data "aws_acm_certificate" "main" {
  region   = "us-east-1" # CloudFront 只接受放在這裡的憑證
  domain   = var.domain
  statuses = ["ISSUED"]
}

resource "aws_cloudfront_vpc_origin" "app" {
  vpc_origin_endpoint_config {
    name                   = "takotable-${var.environment}"
    arn                    = aws_instance.app.arn
    http_port              = 80
    https_port             = 443
    origin_protocol_policy = "http-only" # 這一段在 AWS 的私有網路裡

    # 只用 HTTP 也必須填。
    origin_ssl_protocols {
      items    = ["TLSv1.2"]
      quantity = 1
    }
  }

  depends_on = [aws_internet_gateway.main]
}

# CloudFront 建立 VPC origin 時會在 VPC 裡自動建立這個安全群組，只有我們的 distribution 會用到。
data "aws_security_group" "cloudfront" {
  name   = "CloudFront-VPCOrigins-Service-SG"
  vpc_id = aws_vpc.main.id

  depends_on = [aws_cloudfront_vpc_origin.app]
}

resource "aws_vpc_security_group_ingress_rule" "app_from_cloudfront" {
  security_group_id            = aws_security_group.app.id
  description                  = "HTTP from the CloudFront VPC origin"
  ip_protocol                  = "tcp"
  from_port                    = 80
  to_port                      = 80
  referenced_security_group_id = data.aws_security_group.cloudfront.id
}

resource "aws_cloudfront_distribution" "app" {
  enabled         = true
  is_ipv6_enabled = true
  comment         = "Takotable (${var.environment})"
  aliases         = [var.domain, "*.${var.domain}"]
  price_class     = "PriceClass_200" # 包含台灣的節點
  http_version    = "http2and3"

  origin {
    origin_id   = "app"
    domain_name = aws_instance.app.private_dns

    vpc_origin_config {
      vpc_origin_id = aws_cloudfront_vpc_origin.app.id
      # 兩筆資料之間最多等幾秒。SSE 每 15 秒送一次 heartbeat，LINE Pay 的確認最久 45 秒。
      origin_read_timeout = 60
    }
  }

  # 預設不快取：頁面依登入者與網域而不同，/api/* 也都是即時資料。
  # 轉送所有標頭，Next.js 才看得到原本的網域，知道是哪個品牌。
  default_cache_behavior {
    target_origin_id           = "app"
    viewer_protocol_policy     = "redirect-to-https"
    allowed_methods            = ["GET", "HEAD", "OPTIONS", "PUT", "POST", "PATCH", "DELETE"]
    cached_methods             = ["GET", "HEAD"]
    cache_policy_id            = "4135ea2d-6df8-44a3-9df3-4b5a84be39ad" # Managed-CachingDisabled
    origin_request_policy_id   = "216adef6-5c7f-47e4-b989-5492eafa07d3" # Managed-AllViewer
    response_headers_policy_id = "67f7725c-6f97-4210-82d7-5512b31e9d03" # Managed-SecurityHeadersPolicy
  }

  # JS、CSS 與字型的檔名帶有內容的雜湊，內容變了檔名就會變，可以放心快取。
  ordered_cache_behavior {
    path_pattern               = "/_next/static/*"
    target_origin_id           = "app"
    viewer_protocol_policy     = "redirect-to-https"
    allowed_methods            = ["GET", "HEAD"]
    cached_methods             = ["GET", "HEAD"]
    compress                   = true
    cache_policy_id            = "658327ea-f89d-4fab-a63d-7e88639e58f6" # Managed-CachingOptimized
    response_headers_policy_id = "67f7725c-6f97-4210-82d7-5512b31e9d03" # Managed-SecurityHeadersPolicy
  }

  viewer_certificate {
    acm_certificate_arn      = data.aws_acm_certificate.main.arn
    ssl_support_method       = "sni-only"
    minimum_protocol_version = "TLSv1.2_2021"
  }

  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }
}

# 主網域與所有子網域都指向 CloudFront。cdn. 有自己的紀錄（modules/persistent/images.tf），比萬用紀錄優先。
resource "aws_route53_record" "app" {
  for_each = {
    for pair in setproduct([var.domain, "*.${var.domain}"], ["A", "AAAA"]) : join(" ", pair) => { name = pair[0], type = pair[1] }
  }

  zone_id = data.aws_route53_zone.main.zone_id
  name    = each.value.name
  type    = each.value.type

  alias {
    name                   = aws_cloudfront_distribution.app.domain_name
    zone_id                = aws_cloudfront_distribution.app.hosted_zone_id
    evaluate_target_health = false
  }
}
