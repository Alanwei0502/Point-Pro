# infra/bootstrap

整個 AWS 帳號只需要建一次的基礎設施：

| 檔案 | 建立什麼 |
|---|---|
| `state_bucket.tf` | Terraform state 用的 S3 bucket `point-pro-tfstate-662904412248`：版本控制、SSE-S3 加密、擋掉公開存取、只接受 HTTPS、舊版本 90 天後刪除 |
| `budgets.tf` | 每月預算 `point-pro-monthly`：實際花費超過 US$10、20、30 時各寄一封信 |
| `github_oidc.tf` | GitHub Actions 的 OIDC provider，以及部署用的 IAM role `point-pro-github-actions-deploy`（只信任這個 repo 的 `main`，目前沒有附加任何權限） |
| `backend.tf` | bootstrap 自己的 state 也放在上面那個 bucket（key：`bootstrap/terraform.tfstate`） |

帳號：`662904412248`（別名 `aws-alan-huang-v1`）。region：`ap-east-2`（台北）。
`versions.tf` 與 `backend.tf` 都設了 `allowed_account_ids`，對其他帳號執行會直接報錯。

## 一、只能在 AWS Console 手動做的事

這些步驟牽涉到 root 帳號、密碼與 MFA，必須由帳號擁有者本人操作。

- [x] root 帳號開啟 MFA、root 沒有 access key
- [x] 啟用台北 region：台北是 opt-in region（2019 年之後開的 region 預設關閉），這個帳號已經是 Enabled
- [ ] **啟用 IAM Identity Center**：右上角先把 region 切到「Asia Pacific (Taipei)」，再到 IAM Identity Center 按 Enable。Identity Center 的 region 之後很難換，要和 Terraform 的 region 一致。
- [ ] **建立日常使用的使用者**：Users → Add user，填入自己的 email；收到邀請信後設定密碼，並註冊 MFA。
- [ ] **建立權限集合**：Permission sets → Create → Predefined → `AdministratorAccess`，session duration 建議 4 小時。
- [ ] **指派**：AWS accounts → 勾選 `662904412248` → Assign users or groups → 選上面的使用者與 `AdministratorAccess`。
- [ ] 記下 Identity Center 首頁的 **AWS access portal URL**（形如 `https://d-xxxxxxxxxx.awsapps.com/start`）。

## 二、本機設定 SSO profile

```bash
aws configure sso
```

依序填入：session name `point-pro`、start URL 填上面的 access portal URL、region `ap-east-2`、scopes 直接按 Enter；
瀏覽器授權後選帳號 `662904412248` 與 `AdministratorAccess`，最後的 profile name 填 `point-pro`。

```bash
export AWS_PROFILE=point-pro
aws sts get-caller-identity   # Account 必須是 662904412248
```

之後每天第一次用之前執行 `aws sso login`，取得的是幾小時就過期的臨時憑證，電腦裡不會留下長期的 access key。

> 這台電腦的 `default` profile 是別的 AWS 帳號。操作 Point Pro 前一定要先 `export AWS_PROFILE=point-pro`；
> 忘了的話，Terraform 會因為 `allowed_account_ids` 拒絕執行。

## 三、第一次執行（只有這一次）

S3 backend 要求 bucket 已經存在，但 bucket 正是這裡要建的。所以第一次先用本機 state 建好 bucket，再把 state 搬進去：

```bash
cd infra/bootstrap
cp terraform.tfvars.example terraform.tfvars   # 填入收預算警示的 email（不會進版控）

mv backend.tf backend.tf.off                    # 暫時拿掉 S3 backend，改用本機 state
terraform init
terraform plan                                  # 確認要建立的資源
terraform apply

mv backend.tf.off backend.tf                    # 放回 S3 backend
terraform init -migrate-state                   # 把本機 state 搬進 S3，問的時候回答 yes
terraform plan                                  # 應該顯示 No changes，代表已經改用遠端 state
```

確認 `terraform plan` 是 No changes 之後，就可以刪掉本機的 `terraform.tfstate` 與 `terraform.tfstate.backup`。

AWS 會寄一封信到預算警示的 email，要點連結驗證後才收得到警示。

## 四、驗證 GitHub Actions 的 OIDC

這個 PR 合併後，到 GitHub 的 Actions 分頁 → **AWS OIDC check** → Run workflow（分支選 `main`）。
成功時 `aws sts get-caller-identity` 會印出 `assumed-role/point-pro-github-actions-deploy/...`。

## 之後要改設定

```bash
export AWS_PROFILE=point-pro
aws sso login
cd infra/bootstrap
terraform plan
terraform apply
```
