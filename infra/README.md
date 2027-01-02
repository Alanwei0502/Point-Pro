# infra

用 Terraform 管理的 AWS 基礎設施（部署架構見 [ADR-0007](../docs/adr/0007-ec2-compose-and-rds-deployment.md)）。

> Terraform 的部分由 [S0-6](https://github.com/Alanwei0502/takotable/issues/26)、[S0-7](https://github.com/Alanwei0502/takotable/issues/27)、[S0-8](https://github.com/Alanwei0502/takotable/issues/28) 逐步建立。

## 結構

```
infra/
├── local/        # 本機開發環境（make dev）用的設定；docker-compose.yml 在 repo 根目錄
├── bootstrap/    # 常駐：Terraform state 的 bucket、預算警示、GitHub Actions 的三個 role（見 bootstrap/README.md）
├── shared/       # 常駐，兩個環境共用：ECR、寄信網域
├── modules/      # 環境的內容，QA 與 prod 用同一份；不能直接 apply
│   ├── persistent/   # 憑證、Cognito、圖片（S3 + CloudFront）、部署權限
│   └── app/          # VPC、EC2、RDS、網站的 CloudFront、log 與告警
├── envs/         # 兩個環境各自的設定，在這裡 apply
│   ├── qa/{persistent,app}/
│   └── prod/{persistent,app}/
└── deploy/       # 部署、檢查與示範資料的腳本
    └── host/     # 放到主機上的檔案：compose.yml、Caddyfile、up.sh
```

`bootstrap/`、`shared/` 與 `envs/` 底下的每個目錄有自己的 state，`terraform destroy` 只會影響所在的目錄。

```
瀏覽器 ──HTTPS──► CloudFront ──VPC origin──► EC2 t4g.small（Caddy → Go API / Next.js）
                                                │  只接受 CloudFront，用 SSM 管理，不開 SSH
                                                ▼  只有 EC2 能連 5432
                                           RDS PostgreSQL 18 db.t4g.micro（私有子網路）
```

## QA 與 prod

兩個環境的架構相同，除了 ECR 與寄信網域之外什麼都不共用（[ADR-0007 的 2026-12 修訂](../docs/adr/0007-ec2-compose-and-rds-deployment.md)）：

| | QA | prod |
|---|---|---|
| 網址 | `qa.網域`、`app.qa.網域`、`{品牌}.qa.網域` | `網域`、`app.網域`、`{品牌}.網域` |
| 什麼時候開 | 測試時才建立，用完就拆 | 有餐廳使用時才建立，建立後常駐 |
| 資料 | 示範資料，不備份 | 真實資料，備份 7 天並開啟刪除保護 |
| LINE Pay | sandbox | 正式 |
| 部署 | `main` 的 CI 通過後自動 | QA 成功後，在 GitHub 核准 |
| 搜尋引擎 | 不收錄 | 收錄 |

- **不要把 prod 的資料複製到 QA**，裡面有顧客的個資。
- 只想練習或驗證部署，用 QA 就好，不用建立 prod。

## 費用

region 是 `ap-east-2`（台北）。

| 類別 | 資源 | 做法 |
|---|---|---|
| 按小時計費 | `envs/*/app`：EC2、公有 IPv4、RDS（每個環境每小時約 US$0.05，常駐一個月約 US$42） | QA 用完就拆 |
| 免費或幾乎免費、重建麻煩 | `bootstrap/`、`shared/`、`envs/*/persistent` | 常駐 |

預算警示（US$10 / 20 / 30）收到信時，先確認是不是忘了拆 QA。prod 常駐之後每月會超過 $30，要調高 `bootstrap/variables.tf` 的門檻。

## 第一次上線

都需要網域，所以要先有網域。標 💰 的步驟會花錢，指令都在 CloudShell 執行。

**準備一次**

1. 💰 在 Route 53 主控台註冊網域（按年收費，依字尾不同；hosted zone 每月 US$0.5）。
2. 設定網域，之後的指令都會用到。QA 也是填同一個，不用加 `qa.`：

   ```bash
   echo 'export TF_VAR_domain=你的網域' >> ~/.bashrc && source ~/.bashrc
   ```

3. 套用 `bootstrap/`（[步驟](bootstrap/README.md#三修改設定)）：舊的部署 role 會換成 `takotable-github-actions-` 開頭的 `build`、`deploy-qa`、`deploy-prod` 三個 role。
4. 套用 `shared/`：

   ```bash
   terraform -chdir=infra/shared init && terraform -chdir=infra/shared apply
   ```

   這裡沿用以前 `persistent/` 的 state，已經建立過的 ECR 會因為改名而刪除重建（裡面有映像檔時會刪除失敗，先到主控台清空）。除了 ECR 與它的規則，如果還出現其他刪除，先不要輸入 `yes`。

5. 在 GitHub 的 Settings → Environments 建立兩個 environment，名稱要完全相同：
   - `qa`：Deployment branches 選 Selected branches，只允許 `main`。
   - `prod`：同樣只允許 `main`，再勾選 **Required reviewers** 並加入自己。沒有設定核准的人時，部署流程會拒絕部署 prod。
6. 在 Settings → Secrets and variables → Actions → Variables 新增 `DOMAIN`，值是你的網域。沒有這個變數時不會部署。

**建立 QA**

1. 建立常駐的部分。憑證要等 DNS 驗證，通常幾分鐘：

   ```bash
   terraform -chdir=infra/envs/qa/persistent init && terraform -chdir=infra/envs/qa/persistent apply
   ```

2. 💰 `make infra-up`，再用 `make infra-check` 檢查。
3. Actions → **Deploy** → Run workflow，第一次部署。之後合併到 `main` 就會自動更新。
4. 到 `https://app.qa.網域` 註冊帳號，再用同一個 email 建立示範品牌。門市裝置的 PIN 會印在最後：

   ```bash
   make infra-seed EMAIL=你註冊的email
   ```

5. 測試完執行 `make infra-down`。帳號與圖片會保留，下次從第 2 步開始。

**建立 prod**（有餐廳要使用時）

1. AWS 帳號如果還是 Free plan，先升級成付費方案：免費方案可能不接受 7 天的備份。
2. 把上面第 1 到 3 步的 `qa` 換成 `prod`，也就是 `envs/prod/persistent` 與 `make infra-up ENV=prod`。第 3 步執行後，在 Actions 頁面按 **Review deployments** 核准。

選用的設定：

| 功能 | 要做什麼 |
|---|---|
| 寄信給任何人 | 新帳號只能寄給驗證過的 email；在 SES 主控台申請 production access |
| 訂閱 | 還不能開通：不使用 Stripe，要先換成台灣的金流（見 [payment-accounts.md](../docs/payment-accounts.md)）。`STRIPE_*` 維持預設值即可 |
| GitHub Pages 首頁的登入 | 新增 repository variable `SHOWCASE_APP_URL`，值是後台的完整網址，例如 `https://app.網域`，再手動執行一次 Showcase。沒有設定時按鈕會到「即將開放」頁。環境拆掉時要把變數刪除並重新執行，否則按鈕會連到打不開的網址 |
| prod 的告警信 | `TF_VAR_alert_email` 設成收件人，AWS 會先寄確認信。QA 只有告警狀態，不寄信 |

## 部署

`main` 的 CI 通過後，[`deploy.yml`](../.github/workflows/deploy.yml) 依序：

1. 找出執行中的主機。沒有在執行的環境就略過，兩個都沒有就結束。
2. 建置映像檔並推到 ECR。
3. 部署 QA：透過 SSM 在主機上執行 [`up.sh`](deploy/host/up.sh)（讀設定、跑 migration、換上新版本、檢查），再從外面檢查網站。
4. 等你在 Actions 頁面核准。
5. 用**同一個映像檔**部署 prod，步驟和 QA 相同。

QA 失敗就不會輪到 prod；QA 沒有在執行時直接進入第 4 步。切換時會有幾秒連不上。

- **不想上線某個版本**：按 Reject。還沒處理的核准可能會讓後面的版本排隊，不要的就拒絕掉。
- **新增環境變數**：在擁有那個資源的模組（`modules/persistent/settings.tf` 或 `modules/app/settings.tf`）加一行，兩個環境都 apply 之後重新部署。
- **退回舊版本**：手動執行 Deploy，填入舊的 commit SHA。QA 也會一起換成那個版本。資料庫不會退回，所以 migration 要讓舊程式也能執行。

## 操作環境

都在 AWS CloudShell 執行，自己的電腦不用安裝 AWS CLI，也不用存憑證。先照 [bootstrap/README.md](bootstrap/README.md#二開啟-cloudshell) 開啟 CloudShell，接著在 `~/takotable`：

| 指令 | 做什麼 |
|---|---|
| `make infra-up` | 建立 QA，約 5–10 分鐘（大多在等 RDS）。列出變更後輸入 `yes` 才會執行 |
| `make infra-check` | 確認 SSM 連得到 EC2、Docker 裝好了、EC2 連得到 RDS |
| `make infra-seed EMAIL=...` | 在 QA 建立示範品牌 |
| `make infra-down` | 拆掉 QA。**資料庫的資料會一起刪除，沒有備份** |

前兩個指令加上 `ENV=prod` 就是操作 prod。`make infra-down` 不接受 prod：真的要拆，得先把 `envs/prod/app/main.tf` 的 `keep_data` 改成 `false` 並 apply，再到那個目錄執行 `terraform destroy`。這樣不會留下最後的快照，要保留資料的話先手動建立。

CloudShell 閒置約 20–30 分鐘會中斷，`infra-up` 與 `infra-down` 執行時不要離開。中斷了就重新執行同一個指令，Terraform 會從 state 接著做完；
如果顯示 state 被鎖住（`Error acquiring the state lock`），確認沒有其他人在執行之後，用 `terraform -chdir=infra/envs/qa/app force-unlock <Lock ID>` 解鎖。

連進 EC2 的終端機（在 CloudShell 執行，`--region` 不能省略，因為 CloudShell 開在東京）：

```bash
aws ssm start-session --region ap-east-2 --target "$(terraform -chdir=infra/envs/qa/app output -raw instance_id)"
```

資料庫主密碼由 Terraform 產生，只存在 SSM Parameter Store 的 `/takotable/{環境}/database/master-password`，不會出現在 state 裡。
要更換時在 `envs/{環境}/app/main.tf` 的 `module "app"` 設定 `db_password_version = 2`（之後每次加 1），apply 之後重新部署。

`make lint-infra` 檢查格式與語法，並測試兩個環境互相隔離（`modules/app/tests/`）。不需要 AWS 憑證，CI 也會跑。
