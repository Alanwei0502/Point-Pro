# 存放映像檔的 ECR repository：takotable/api、takotable/web，以及只在 QA 使用的 takotable/seed（示範資料）。
# 兩個環境共用：在 QA 測過的和 prod 上線的是同一個映像檔，不重新建置。

resource "aws_ecr_repository" "app" {
  for_each = toset(["api", "web", "seed"])

  name = "takotable/${each.key}"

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
        description  = "Keep the 30 most recent tagged images"
        selection = {
          tagStatus      = "tagged"
          tagPatternList = ["*"]
          countType      = "imageCountMoreThan"
          countNumber    = 30 # QA 部署得比 prod 頻繁，太少的話 prod 正在用的會被清掉
        }
        action = { type = "expire" }
      },
    ]
  })
}
