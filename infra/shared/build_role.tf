# GitHub Actions 建置映像檔時能做的事：推到 ECR，以及看有哪些主機在執行。
# 對主機執行指令的權限在各環境自己的 role（modules/persistent/deploy_role.tf）。

data "aws_iam_policy_document" "build" {
  statement {
    sid       = "LogInToEcr"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"] # 這個動作不能指定 repository
  }

  statement {
    sid = "PushImages"
    actions = [
      "ecr:BatchCheckLayerAvailability",
      "ecr:BatchGetImage",
      "ecr:CompleteLayerUpload",
      "ecr:DescribeImages",
      "ecr:InitiateLayerUpload",
      "ecr:PutImage",
      "ecr:UploadLayerPart",
    ]
    resources = [for repo in aws_ecr_repository.app : repo.arn]
  }

  statement {
    sid       = "FindServers"
    actions   = ["ec2:DescribeInstances"]
    resources = ["*"] # 這個動作不能指定資源
  }
}

resource "aws_iam_role_policy" "build" {
  name   = "build"
  role   = "takotable-github-actions-build"
  policy = data.aws_iam_policy_document.build.json
}
