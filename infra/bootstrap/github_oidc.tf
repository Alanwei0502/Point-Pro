# 讓 GitHub Actions 用 OIDC 換取 AWS 的臨時憑證，repo 裡不用存任何長期的 access key。
#
#   GitHub Actions ──(GitHub 簽發的 JWT)──► AWS STS ──(驗證 JWT 的 aud、sub)──► 1 小時有效的臨時憑證

resource "aws_iam_openid_connect_provider" "github" {
  url            = "https://token.actions.githubusercontent.com"
  client_id_list = ["sts.amazonaws.com"]
  # 不用填 thumbprint_list：AWS 對 GitHub 的 OIDC provider 改用自己信任的 CA 驗證憑證。
}

# 誰可以扮演這個 role：只有這個 repo、而且是 main 分支上跑的 workflow。
# PR、其他分支、fork 的 workflow 拿到的 JWT sub 不一樣，都會被拒絕。
data "aws_iam_policy_document" "github_actions_trust" {
  statement {
    effect  = "Allow"
    actions = ["sts:AssumeRoleWithWebIdentity"]

    principals {
      type        = "Federated"
      identifiers = [aws_iam_openid_connect_provider.github.arn]
    }

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = ["repo:${var.github_repository}:ref:refs/heads/main"]
    }
  }
}

resource "aws_iam_role" "github_actions_deploy" {
  name = "point-pro-github-actions-deploy"
  # IAM 的 description 不接受中文，而且 plan 檢查不出來，apply 時才會報 ValidationError。
  description          = "Deploys Point Pro from GitHub Actions (${var.github_repository}, main) via OIDC"
  assume_role_policy   = data.aws_iam_policy_document.github_actions_trust.json
  max_session_duration = 3600
}

# 最小權限：目前沒有附加任何權限。
# 確認身分用的 sts:GetCallerIdentity 不需要權限，所以現在就能驗證 OIDC 是否接通。
# 之後的 issue 需要什麼再加什麼，例如 S0-9 的 CD 要推 ECR 映像檔、透過 SSM 下指令到 EC2。
