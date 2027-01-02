# 讓 GitHub Actions 用 OIDC 換取 AWS 的臨時憑證，repo 裡不用存任何長期的 access key。
#
#   GitHub Actions ──(GitHub 簽發的 JWT)──► AWS STS ──(驗證 JWT 的 aud、sub)──► 1 小時有效的臨時憑證

resource "aws_iam_openid_connect_provider" "github" {
  url            = "https://token.actions.githubusercontent.com"
  client_id_list = ["sts.amazonaws.com"]
  # 不用填 thumbprint_list：AWS 對 GitHub 的 OIDC provider 改用自己信任的 CA 驗證憑證。
}

# 三個 role，一個只做一件事：
#
#   build        建置映像檔並推到 ECR            main 分支上的 job
#   deploy-qa    對 QA 的主機執行部署指令        使用 GitHub Environment「qa」的 job
#   deploy-prod  對 prod 的主機執行部署指令      使用 GitHub Environment「prod」的 job，要先有人核准
#
# job 一旦使用 Environment，JWT 的 sub 就從分支變成 Environment 的名稱。
locals {
  github_actions_roles = {
    build       = "ref:refs/heads/main"
    deploy-qa   = "environment:qa"
    deploy-prod = "environment:prod"
  }
}

# 誰可以扮演這些 role：只有這個 repo、而且是 main 分支上跑的 workflow。
# PR、其他分支、fork 的 workflow 都會被拒絕。
data "aws_iam_policy_document" "github_actions_trust" {
  for_each = local.github_actions_roles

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
      values   = ["repo:${var.github_oidc_repository}:${each.value}"]
    }

    # 使用 Environment 時 sub 不含分支，要另外檢查，否則任何分支都能部署。
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:ref"
      values   = ["refs/heads/main"]
    }
  }
}

# 權限由用得到的那一層附加：build 在 shared/build_role.tf，deploy-* 在 modules/persistent/deploy_role.tf。
resource "aws_iam_role" "github_actions" {
  for_each = local.github_actions_roles

  name = "takotable-github-actions-${each.key}"
  # IAM 的 description 不接受中文，而且 plan 檢查不出來，apply 時才會報 ValidationError。
  description          = "GitHub Actions ${each.key} (${var.github_repository}, main) via OIDC"
  assume_role_policy   = data.aws_iam_policy_document.github_actions_trust[each.key].json
  max_session_duration = 3600
}
