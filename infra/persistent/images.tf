# 餐點圖片。瀏覽器用 API 簽發的網址直接上傳，讀取則經過 CloudFront（S0-8 加上）。
# 放在 persistent/：正式環境常常拆掉重建，圖片要留著。

resource "aws_s3_bucket" "images" {
  # bucket 名稱全球唯一，加上帳號 ID 避免和別人撞名。
  bucket = "point-pro-images-${var.account_id}"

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
    allowed_origins = var.app_urls
    allowed_headers = ["content-type"]
    max_age_seconds = 3600
  }
}
