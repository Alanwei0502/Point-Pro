# 存放正式環境映像檔的 ECR repository：point-pro/api、point-pro/web。
# 放在常駐的這一層：正式環境拆掉之後映像檔還在，重建時直接拉下來用。

resource "aws_ecr_repository" "app" {
  for_each = toset(["api", "web"])

  name = "point-pro/${each.key}"

  # 標籤不能覆蓋：映像檔用 git commit 當標籤，同一個標籤永遠是同一份內容，回滾才可靠。
  image_tag_mutability = "IMMUTABLE"

  # 推上來時掃描作業系統套件的已知漏洞（basic scanning，免費）。
  image_scanning_configuration {
    scan_on_push = true
  }
}

# ECR 依儲存量收費（每 GB 每月 US$0.1），所以自動清掉舊的映像檔。
resource "aws_ecr_lifecycle_policy" "app" {
  for_each = aws_ecr_repository.app

  repository = each.value.name

  policy = jsonencode({
    rules = [
      {
        rulePriority = 1
        description  = "Expire untagged images after 7 days"
        selection = {
          tagStatus   = "untagged"
          countType   = "sinceImagePushed"
          countUnit   = "days"
          countNumber = 7
        }
        action = { type = "expire" }
      },
      {
        rulePriority = 2
        description  = "Keep the 10 most recent tagged images"
        selection = {
          tagStatus      = "tagged"
          tagPatternList = ["*"]
          countType      = "imageCountMoreThan"
          countNumber    = 10
        }
        action = { type = "expire" }
      },
    ]
  })
}
