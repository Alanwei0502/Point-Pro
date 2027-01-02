# Terraform state 用的 S3 bucket。每個目錄都把 state 存在這裡，
# 用不同的 key 區分（例如 bootstrap/terraform.tfstate、envs/qa/app/terraform.tfstate）。

resource "aws_s3_bucket" "tfstate" {
  # bucket 名稱全球唯一，加上帳號 ID 避免和別人撞名。
  # 前綴是產品的舊名稱：S3 的 bucket 不能改名，而所有 state 都在裡面，所以保留。
  bucket = "point-pro-tfstate-${var.account_id}"

  # state 不見等於 Terraform 忘了自己建過什麼，所以不允許 terraform destroy 刪掉它。
  lifecycle {
    prevent_destroy = true
  }
}

# 版本控制：每次寫入 state 都保留舊版本，改壞了可以還原。
resource "aws_s3_bucket_versioning" "tfstate" {
  bucket = aws_s3_bucket.tfstate.id

  versioning_configuration {
    status = "Enabled"
  }
}

# 舊版本保留 90 天就夠用了，不然 state 每次 apply 都會多一份，越積越多。
resource "aws_s3_bucket_lifecycle_configuration" "tfstate" {
  bucket = aws_s3_bucket.tfstate.id

  rule {
    id     = "expire-old-state-versions"
    status = "Enabled"

    filter {}

    noncurrent_version_expiration {
      noncurrent_days = 90
    }

    abort_incomplete_multipart_upload {
      days_after_initiation = 7
    }
  }

  depends_on = [aws_s3_bucket_versioning.tfstate]
}

# 伺服器端加密。state 裡可能有資料庫密碼等機密，一定要加密。
# 用 S3 自己管理的金鑰（SSE-S3），不用額外付 KMS 的費用。
resource "aws_s3_bucket_server_side_encryption_configuration" "tfstate" {
  bucket = aws_s3_bucket.tfstate.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

# 擋掉所有公開存取，就算之後有人誤設了公開的 policy 或 ACL 也不會生效。
resource "aws_s3_bucket_public_access_block" "tfstate" {
  bucket = aws_s3_bucket.tfstate.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# 停用 ACL，存取權限只由 IAM 與 bucket policy 決定。
resource "aws_s3_bucket_ownership_controls" "tfstate" {
  bucket = aws_s3_bucket.tfstate.id

  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

# 只接受 HTTPS 的請求。
data "aws_iam_policy_document" "tfstate" {
  statement {
    sid       = "DenyInsecureTransport"
    effect    = "Deny"
    actions   = ["s3:*"]
    resources = [aws_s3_bucket.tfstate.arn, "${aws_s3_bucket.tfstate.arn}/*"]

    principals {
      type        = "*"
      identifiers = ["*"]
    }

    condition {
      test     = "Bool"
      variable = "aws:SecureTransport"
      values   = ["false"]
    }
  }
}

resource "aws_s3_bucket_policy" "tfstate" {
  bucket = aws_s3_bucket.tfstate.id
  policy = data.aws_iam_policy_document.tfstate.json

  depends_on = [aws_s3_bucket_public_access_block.tfstate]
}
