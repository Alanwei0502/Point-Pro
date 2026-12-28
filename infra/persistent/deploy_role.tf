# GitHub Actions 部署時能做的事（role 本身在 bootstrap/github_oidc.tf，只有 main 分支能使用）。

data "aws_iam_policy_document" "deploy" {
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
    sid       = "FindServer"
    actions   = ["ec2:DescribeInstances", "ssm:GetCommandInvocation"]
    resources = ["*"] # 這兩個動作不能指定資源
  }

  # 在主機上執行指令等於擁有主機的權限，所以只限 prod 這一組的主機。
  statement {
    sid       = "RunCommandOnServer"
    actions   = ["ssm:SendCommand"]
    resources = ["arn:aws:ec2:${var.region}:${var.account_id}:instance/*"]

    condition {
      test     = "StringEquals"
      variable = "ssm:resourceTag/Stack"
      values   = ["prod"]
    }
  }

  statement {
    sid       = "UseShellScriptDocument"
    actions   = ["ssm:SendCommand"]
    resources = ["arn:aws:ssm:${var.region}::document/AWS-RunShellScript"]
  }
}

resource "aws_iam_role_policy" "deploy" {
  name   = "deploy"
  role   = "point-pro-github-actions-deploy"
  policy = data.aws_iam_policy_document.deploy.json
}
