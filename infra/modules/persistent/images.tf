# 餐點圖片。瀏覽器用 API 簽發的網址直接上傳，讀取則經過 CloudFront（https://cdn.{網域}）。
# 放在常駐的這一層：主機與資料庫拆掉重建時，圖片要留著。

resource "aws_s3_bucket" "images" {
  # bucket 名稱全球唯一，加上帳號 ID 避免和別人撞名。
  bucket = "takotable-${var.environment}-images-${var.account_id}"

  # 圖片是使用者上傳的資料，不允許 terraform destroy 刪掉。
  lifecycle {
    prevent_destroy = true
  }
}

# bucket 本身不公開，讀取一律經過 CloudFront。
resource "aws_s3_bucket_public_access_block" "images" {
  bucket = aws_s3_bucket.images.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_ownership_controls" "images" {
  bucket = aws_s3_bucket.images.id

  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "images" {
  bucket = aws_s3_bucket.images.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

# 後台頁面和 S3 是不同網域，瀏覽器要 S3 同意才會送出上傳的請求。
resource "aws_s3_bucket_cors_configuration" "images" {
  bucket = aws_s3_bucket.images.id

  cors_rule {
    allowed_methods = ["PUT"]
    allowed_origins = [local.app_url]
    allowed_headers = ["content-type"]
    max_age_seconds = 3600
  }
}

# CloudFront 用自己的身分讀 bucket（OAC），bucket 只允許這一個 distribution。
resource "aws_cloudfront_origin_access_control" "images" {
  name                              = "takotable-${var.environment}-images"
  origin_access_control_origin_type = "s3"
  signing_behavior                  = "always"
  signing_protocol                  = "sigv4"
}

data "aws_iam_policy_document" "images_read" {
  statement {
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.images.arn}/*"]

    principals {
      type        = "Service"
      identifiers = ["cloudfront.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "AWS:SourceArn"
      values   = [aws_cloudfront_distribution.images.arn]
    }
  }
}

resource "aws_s3_bucket_policy" "images" {
  bucket = aws_s3_bucket.images.id
  policy = data.aws_iam_policy_document.images_read.json
}

# 圖片和網站用不同的網域：使用者上傳的檔案拿不到後台的 cookie。
# cdn 是保留字（apps/api/internal/brand/slug.go），不會有品牌使用。
resource "aws_cloudfront_distribution" "images" {
  enabled         = true
  is_ipv6_enabled = true
  comment         = "Takotable menu images (${var.environment})"
  aliases         = ["cdn.${var.domain}"]
  price_class     = "PriceClass_200" # 包含台灣的節點

  origin {
    origin_id                = "images"
    domain_name              = aws_s3_bucket.images.bucket_regional_domain_name
    origin_access_control_id = aws_cloudfront_origin_access_control.images.id
  }

  # 每次上傳都是新的檔名，所以可以一直快取。
  default_cache_behavior {
    target_origin_id           = "images"
    viewer_protocol_policy     = "redirect-to-https"
    allowed_methods            = ["GET", "HEAD"]
    cached_methods             = ["GET", "HEAD"]
    cache_policy_id            = "658327ea-f89d-4fab-a63d-7e88639e58f6" # Managed-CachingOptimized
    response_headers_policy_id = "67f7725c-6f97-4210-82d7-5512b31e9d03" # Managed-SecurityHeadersPolicy
  }

  viewer_certificate {
    acm_certificate_arn      = aws_acm_certificate_validation.main.certificate_arn
    ssl_support_method       = "sni-only"
    minimum_protocol_version = "TLSv1.2_2021"
  }

  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }
}

resource "aws_route53_record" "images" {
  for_each = toset(["A", "AAAA"])

  zone_id = data.aws_route53_zone.main.zone_id
  name    = "cdn.${var.domain}"
  type    = each.key

  alias {
    name                   = aws_cloudfront_distribution.images.domain_name
    zone_id                = aws_cloudfront_distribution.images.hosted_zone_id
    evaluate_target_health = false
  }
}
