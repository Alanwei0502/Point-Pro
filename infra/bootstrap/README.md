# infra/bootstrap

整個 AWS 帳號只需要建一次的基礎設施：

| 檔案 | 建立什麼 |
|---|---|
| `state_bucket.tf` | Terraform state 用的 S3 bucket `point-pro-tfstate-662904412248`：版本控制、SSE-S3 加密、擋掉公開存取、只接受 HTTPS、舊版本 90 天後刪除 |
| `budgets.tf` | 每月預算 `takotable-monthly`：實際花費超過 US$10、20、30 時各寄一封信 |
| `github_oidc.tf` | GitHub Actions 的 OIDC provider，以及三個 IAM role `takotable-github-actions-{build,deploy-qa,deploy-prod}`（只信任這個 repo 的 `main`；後兩個還要使用同名的 GitHub Environment） |
| `backend.tf` | bootstrap 自己的 state 也放在上面那個 bucket（key：`bootstrap/terraform.tfstate`） |

帳號：`662904412248`（別名 `aws-alan-huang-v1`）。region：`ap-east-2`（台北）。
`versions.tf` 與 `backend.tf` 都設了 `allowed_account_ids`，對其他帳號執行會直接報錯。

> **現況**：這些資源已經在 2026-12-24 建好，state 也在 S3 裡；GitHub Actions 的 role 之後改成三個，預算與 role 也改用新名稱，要再 apply 一次（會看到舊的預算與 role 被刪除重建；bucket 不能改名，不該有變更）。
> CloudShell 裡以前下載的程式碼如果在別的目錄，先用 `mv` 改成 `~/takotable`，`terraform.tfvars` 才會一起留下。平常要改設定，看「[二、開啟 CloudShell](#二開啟-cloudshell)」與
> 「[三、修改設定](#三修改設定)」就好；「[附錄](#附錄第一次建立的步驟)」只有在全新的 AWS 帳號重建時才用得到。

## 一、只能在 AWS Console 手動做的事

這些步驟牽涉到 root 帳號、密碼與 MFA，必須由帳號擁有者本人操作。

- [x] root 帳號開啟 MFA、root 沒有 access key
- [x] 啟用台北 region：台北是 opt-in region（2019 年之後開的 region 預設關閉），這個帳號已經是 Enabled
- [x] 日常使用的 IAM user 開啟 MFA；平常用它登入，不用 root，也不建立長期的 access key（CloudShell 會沿用登入身分）
- [ ] 驗證預算警示的 email：AWS Budgets 會寄一封驗證信，**點了信裡的連結才收得到警示**。
  點之前要先登入這個 AWS 帳號；連結 12 小時後失效，過期就到 Budgets → `takotable-monthly` 按 Send verifications 重寄。

> **為什麼不用 IAM Identity Center（SSO）**：啟用它會建立 AWS Organizations，而帳號一加入 Organizations，
> Free plan 就會自動升級成付費方案，剩下的 credits 也會失效。只有一個人使用時，IAM user 加 MFA 就夠了；有第二個人要操作 AWS 時再重新評估。

## 二、開啟 CloudShell

Terraform 在 AWS CloudShell 執行（瀏覽器裡的 Linux 終端機）。它直接沿用 Console 的登入身分，
所以自己的電腦不用安裝 AWS CLI、不用存憑證，也不會誤用電腦裡其他 AWS 帳號的 profile。

1. 用日常的 IAM user 登入 AWS Console，確認右上角顯示的不是 root。
2. 右上角的 region 切到**東京（ap-northeast-1）**，再開 CloudShell。台北沒有 CloudShell；
   資源建在哪裡由 `region` 變數決定，仍然是台北，和 CloudShell 開在哪裡無關。
3. 第一次使用時下載程式碼（之後改用 `git pull`）：

   ```bash
   git clone https://github.com/Alanwei0502/takotable.git ~/takotable
   ```

4. 每次開新的工作階段都要下載 Terraform，並核對檢查碼（版本和 CI 一致）：

   ```bash
   V=1.17.3
   F=terraform_${V}_linux_amd64.zip
   U=https://releases.hashicorp.com/terraform/$V
   mkdir -p /tmp/tf && cd /tmp/tf
   curl -fsSO $U/$F && curl -fsSO $U/terraform_${V}_SHA256SUMS
   grep $F terraform_${V}_SHA256SUMS | sha256sum -c && unzip -oq $F   # 要看到 OK
   mkdir -p /tmp/tfplugins
   export PATH=/tmp/tf:$PATH TF_PLUGIN_CACHE_DIR=/tmp/tfplugins
   ```

5. 確認身分：

   ```bash
   aws sts get-caller-identity   # Account 是 662904412248，Arn 是 user/...，不是 root
   ```

CloudShell 的檔案放哪裡有差別：

| 位置 | 保留多久 | 放什麼 |
|---|---|---|
| `~`（1 GB） | 會保留；連續 120 天沒使用會被清除 | 程式碼、`terraform.tfvars` |
| `/tmp` | 工作階段結束就清空 | Terraform 執行檔、provider（`TF_PLUGIN_CACHE_DIR`，所有 Terraform 目錄共用一份） |

閒置約 20–30 分鐘工作階段就會中斷，所以 `apply` 執行時不要離開。

## 三、修改設定

先在 repo 改 `.tf` 並透過 PR 合併，再到 CloudShell 套用：

```bash
cd ~/takotable && git pull
cd infra/bootstrap
cat terraform.tfvars                    # 不見了就從 terraform.tfvars.example 複製一份再填
terraform init
terraform plan -out=/tmp/boot.tfplan    # 看清楚要新增、修改、刪除什麼
terraform apply /tmp/boot.tfplan        # 只套用剛才看過的那份 plan
```

`plan` 通過不代表 `apply` 一定成功：有些規則要等 AWS 收到請求才會檢查（例如 IAM role 的 `description` 不接受中文）。
`apply` 中途失敗時，已經建好的資源都記在 state 裡，修正後重新 `plan`、`apply` 就會接著做完。

## 四、驗證 GitHub Actions 的 OIDC

到 GitHub 的 Actions 分頁 → **AWS OIDC check** → Run workflow（分支選 `main`，其他分支會被 AWS 拒絕）。
成功時 `aws sts get-caller-identity` 會印出 `assumed-role/takotable-github-actions-build/...`。

## 附錄：第一次建立的步驟

S3 backend 要求 bucket 已經存在，但 bucket 正是這裡要建的。所以第一次先把 state 存成 CloudShell 裡的檔案，bucket 建好後再搬進去。
先完成「二、開啟 CloudShell」，接著：

```bash
cd ~/takotable/infra/bootstrap
cp terraform.tfvars.example terraform.tfvars   # 填入收預算警示的 email（不會進版控）

mv backend.tf backend.tf.off                    # 暫時拿掉 S3 backend，state 先存成檔案
terraform init
terraform plan -out=/tmp/boot.tfplan            # 確認要建立的資源
terraform apply /tmp/boot.tfplan

mv backend.tf.off backend.tf                    # 放回 S3 backend
terraform init -migrate-state                   # 把 state 搬進 S3，問的時候回答 yes
terraform plan                                  # 應該顯示 No changes，代表已經改用遠端 state

rm terraform.tfstate terraform.tfstate.backup   # 看到 No changes 之後才刪
```

一定要在 `~` 底下執行：state 搬進 S3 之前只有這一份，放在 `/tmp` 會隨工作階段消失。
