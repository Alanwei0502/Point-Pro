# 跑 Docker Compose 的主機。部署的內容（Compose 檔、Caddyfile、映像檔）由 GitHub Actions 送上去（deploy.sh）。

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

  tags = { Name = "point-pro-prod-app" }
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
  name               = "point-pro-prod-app"
  description        = "Application server: SSM management and pulling images from ECR"
  assume_role_policy = data.aws_iam_policy_document.app_trust.json
}

resource "aws_iam_role_policy_attachment" "app" {
  for_each = toset([
    # SSM Session Manager 與 Run Command。也包含讀取 Parameter Store，資料庫密碼就是這樣拿的。
    "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore",
    # 從 ECR 拉映像檔（不能推）。
    "arn:aws:iam::aws:policy/AmazonEC2ContainerRegistryPullOnly",
  ])

  role       = aws_iam_role.app.name
  policy_arn = each.value
}

# 部署時一次讀出整組環境變數（app/up.sh）。上面的 SSM 政策只允許逐一讀取。
data "aws_iam_policy_document" "app_settings" {
  statement {
    actions   = ["ssm:GetParametersByPath"]
    resources = ["arn:aws:ssm:${var.region}:${var.account_id}:parameter/point-pro/prod/*"]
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
    resources = ["arn:aws:s3:::point-pro-images-${var.account_id}/brands/*"]
  }
}

resource "aws_iam_role_policy" "app_images" {
  name   = "upload-images"
  role   = aws_iam_role.app.name
  policy = data.aws_iam_policy_document.app_images.json
}

# 訂位確認信用 SES 寄。只能用 MAIL_FROM 的網域當寄件人；網域在 persistent/domain.tf 驗證。
data "aws_iam_policy_document" "app_mail" {
  statement {
    actions   = ["ses:SendEmail"]
    resources = ["arn:aws:ses:${var.region}:${var.account_id}:identity/*"]
  }
}

resource "aws_iam_role_policy" "app_mail" {
  name   = "send-mail"
  role   = aws_iam_role.app.name
  policy = data.aws_iam_policy_document.app_mail.json
}

# EC2 不能直接掛 role，要透過 instance profile 這層包裝。
resource "aws_iam_instance_profile" "app" {
  name = "point-pro-prod-app"
  role = aws_iam_role.app.name
}
