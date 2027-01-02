# 跑 Docker Compose 的主機。部署的內容（Compose 檔、Caddyfile、映像檔）由 GitHub Actions 送上去（infra/deploy/deploy.sh）。

# 最新的 Amazon Linux 2023（arm64）AMI ID，AWS 會持續更新這個公開參數。
data "aws_ssm_parameter" "al2023_arm64" {
  name = "/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-arm64"
}

resource "aws_instance" "app" {
  ami           = data.aws_ssm_parameter.al2023_arm64.insecure_value
  instance_type = "t4g.small" # 2 vCPU（ARM）、2 GB 記憶體

  subnet_id                   = aws_subnet.public.id
  vpc_security_group_ids      = [aws_security_group.app.id]
  associate_public_ip_address = true # 沒有 NAT，要有公有 IP 才能連外
  iam_instance_profile        = aws_iam_instance_profile.app.name

  # 第一次開機時安裝 Docker。改了腳本就重建主機：主機上不放資料，重建比手動修改可靠。
  user_data                   = file("${path.module}/user_data.sh")
  user_data_replace_on_change = true

  # t4g 預設是 unlimited：CPU 長時間滿載會另外計費。standard 則是降速，不會多收錢。
  credit_specification {
    cpu_credits = "standard"
  }

  # 主機上的程式從 metadata 服務（169.254.169.254）取得 role 的臨時憑證。
  # 強制用 IMDSv2（要先拿 token）。從容器連過去會多經過一個網路節點，所以上限是 2：
  # API 在容器裡執行，要用這個 role 簽發圖片的上傳網址。代價是主機上每個容器都拿得到這個 role，
  # 所以主機上只跑自己的映像檔，role 的權限也只給用得到的。
  metadata_options {
    http_tokens                 = "required"
    http_put_response_hop_limit = 2
  }

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
    encrypted   = true
  }

  lifecycle {
    # AWS 每隔幾週就發布新的 AMI。不忽略的話，每次 apply 都可能重建主機；重建時才會用到新的。
    ignore_changes = [ami]
  }

  # 這兩件事 Terraform 從參照看不出來：開機腳本要連外下載，SSM agent 要有權限才能註冊。
  depends_on = [
    aws_route_table_association.public,
    aws_vpc_security_group_egress_rule.app_all,
    aws_iam_role_policy_attachment.app,
  ]

  tags = { Name = "takotable-${var.environment}-app" }
}

# ---- 主機的 IAM role：主機上的程式用它的臨時憑證呼叫 AWS，不用放 access key ----

data "aws_iam_policy_document" "app_trust" {
  statement {
    effect  = "Allow"
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["ec2.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "app" {
  name               = "takotable-${var.environment}-app"
  description        = "Application server: SSM management and pulling images from ECR"
  assume_role_policy = data.aws_iam_policy_document.app_trust.json
}

resource "aws_iam_role_policy_attachment" "app" {
  for_each = toset([
    # SSM Session Manager 與 Run Command。也包含讀取 Parameter Store，下面再限制成只有自己的環境。
    "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore",
    # 從 ECR 拉映像檔（不能推）。
    "arn:aws:iam::aws:policy/AmazonEC2ContainerRegistryPullOnly",
  ])

  role       = aws_iam_role.app.name
  policy_arn = each.value
}

locals {
  own_parameters = "arn:aws:ssm:${var.region}:${var.account_id}:parameter/takotable/${var.environment}/*"
}

data "aws_iam_policy_document" "app_settings" {
  # 部署時一次讀出整組環境變數（infra/deploy/host/up.sh）。上面的 SSM 政策只允許逐一讀取。
  statement {
    actions   = ["ssm:GetParametersByPath"]
    resources = [local.own_parameters]
  }

  # 上面的 SSM 政策可以讀整個帳號的參數，QA 的主機會讀得到 prod 的資料庫密碼。
  # 明確的 Deny 優先於任何 Allow，所以只剩下自己環境的讀得到。
  statement {
    effect        = "Deny"
    actions       = ["ssm:GetParameter", "ssm:GetParameters", "ssm:GetParametersByPath", "ssm:GetParameterHistory"]
    not_resources = [local.own_parameters]
  }
}

resource "aws_iam_role_policy" "app_settings" {
  name   = "read-settings"
  role   = aws_iam_role.app.name
  policy = data.aws_iam_policy_document.app_settings.json
}

# API 簽發的上傳網址用的是這個 role 的權限，所以 role 要能寫入圖片的 bucket；
# 換掉或刪除的圖片也由 API 清除。
data "aws_iam_policy_document" "app_images" {
  statement {
    actions   = ["s3:PutObject", "s3:DeleteObject"]
    resources = ["arn:aws:s3:::takotable-${var.environment}-images-${var.account_id}/brands/*"]
  }
}

resource "aws_iam_role_policy" "app_images" {
  name   = "upload-images"
  role   = aws_iam_role.app.name
  policy = data.aws_iam_policy_document.app_images.json
}

# 訂位確認信用 SES 寄。寄信網域由兩個環境共用（shared/mail.tf），所以限制只能用自己的寄件人。
data "aws_iam_policy_document" "app_mail" {
  statement {
    actions   = ["ses:SendEmail"]
    resources = ["arn:aws:ses:${var.region}:${var.account_id}:identity/*"]

    condition {
      test     = "StringEquals"
      variable = "ses:FromAddress"
      values   = [local.mail_from]
    }
  }
}

resource "aws_iam_role_policy" "app_mail" {
  name   = "send-mail"
  role   = aws_iam_role.app.name
  policy = data.aws_iam_policy_document.app_mail.json
}

# 成員離開所有品牌之後，API 刪除他的登入帳號。user pool 在常駐的那一層，這裡用標籤找：
# 兩個環境在同一個 AWS 帳號，沒有這個條件的話，QA 的主機可以刪除 prod 的帳號。
data "aws_iam_policy_document" "app_logins" {
  statement {
    actions   = ["cognito-idp:AdminListGroupsForUser", "cognito-idp:AdminDeleteUser"]
    resources = ["arn:aws:cognito-idp:${var.region}:${var.account_id}:userpool/*"]

    condition {
      test     = "StringEquals"
      variable = "aws:ResourceTag/Environment"
      values   = [var.environment]
    }
  }
}

resource "aws_iam_role_policy" "app_logins" {
  name   = "remove-logins"
  role   = aws_iam_role.app.name
  policy = data.aws_iam_policy_document.app_logins.json
}

# EC2 不能直接掛 role，要透過 instance profile 這層包裝。
resource "aws_iam_instance_profile" "app" {
  name = "takotable-${var.environment}-app"
  role = aws_iam_role.app.name
}
