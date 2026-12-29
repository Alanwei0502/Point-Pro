# GitHub Actions 部署這個環境時能做的事：只能對這個環境的主機執行指令。
# role 本身在 bootstrap/github_oidc.tf，只有 main 分支、而且用同名 GitHub Environment 的 job 能使用。

data "aws_iam_policy_document" "deploy" {
  statement {
    sid       = "ReadCommandResult"
    actions   = ["ssm:GetCommandInvocation"]
    resources = ["*"] # 這個動作不能指定資源
  }

  # 在主機上執行指令等於擁有主機的權限，所以用標籤限制環境：部署 QA 的 role 碰不到 prod。
  statement {
    sid       = "RunCommandOnServer"
    actions   = ["ssm:SendCommand"]
    resources = ["arn:aws:ec2:${var.region}:${var.account_id}:instance/*"]

    condition {
      test     = "StringEquals"
      variable = "ssm:resourceTag/Environment"
      values   = [var.environment]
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
  role   = "point-pro-github-actions-deploy-${var.environment}"
  policy = data.aws_iam_policy_document.deploy.json
}
