# 申請 LINE Pay 與 Stripe 的測試帳號

程式目前只用模擬的服務測過（`internal/devlinepay`、`internal/devstripe`）。要接真正的測試環境，得先由人申請帳號。
內容依照 2026 年 12 月的官方文件，連結附在每一節。

| 服務 | 用途 | 現在能不能申請 |
|---|---|---|
| LINE Pay sandbox | 顧客在店裡付款，款項進入各門市自己的帳戶 | 可以 |
| Stripe | 品牌付月費給 Point-Pro | 測試可以；**正式收款不行，Stripe 不支援台灣的商家** |

申請到的密鑰不要貼在聊天、issue 或 commit 裡。

## LINE Pay sandbox

1. 開啟 <https://developers-pay.line.me/sandbox>，按「Apply for a sandbox account」。表單如果要選類型與國家，選**線上付款（Online）**與台灣。
   一個 email 只能申請一個，線上與線下只能擇一。
2. 用收到的帳號登入 LINE Pay 商家中心。
3. 到「Developer Tools → Manage Link Key」（管理連結金鑰）按 View，輸入寄到 email 的驗證碼，就會看到 Channel ID 與 Channel Secret Key。
4. 準備一支有登入 LINE 個人帳號的手機，測試付款時要用。

申請到之後，在門市的「設定 → LINE Pay」填入 Channel ID 與 Channel Secret，並把 `LINE_PAY_URL` 改成 `https://sandbox-api-pay.line.me`。正式環境預設就是 sandbox（`infra/prod/variables.tf`）。

**要在測試時確認的事**，官方文件沒有寫：

- 付款後回到店家的網址能不能用 `http` 或 `localhost`。
- sandbox 完成付款時會不會真的扣款。先用最小的金額。
- 主機的 IP 需不需要先登記。文件只提到線下付款的 API。

### 門市正式收款

每家門市要自己[申請成為合作商店](https://pay.line.me/portal/tw/merchant-apply/)：

- **公司或行號**：登記文件、負責人身分證、與登記名稱相同的存摺。
- **個人商店**：負責人身分證、本人的存摺、店面照片與價目表。有統一編號的店不能用個人商店申請。

來源：[Sandbox](https://developers-pay.line.me/sandbox)、[FAQ](https://developers-pay.line.me/faq)、[合作商店申請](https://pay.line.me/portal/tw/merchant-apply/)

## Stripe

[Stripe 支援的國家](https://stripe.com/global)沒有台灣，用台灣的公司或個人不能開通正式收款。**要先決定訂閱費怎麼收**，再決定要不要申請：

| 選擇 | 影響 |
|---|---|
| 改用台灣的金流定期定額 | 程式要改：重寫 `internal/platform/stripe` 與訂閱的通知處理，付款與管理頁面可能要自己做 |
| 在 Stripe 支援的國家成立公司 | 程式不用改，但有設立、報稅與維護的費用 |
| 先不開放付費方案 | 不用改。免費方案只能有一家門市，要開多店的品牌得等收費方式決定 |

如果確定用 Stripe，測試環境的步驟（註冊時的國家清單可能沒有台灣）：

1. 在 <https://dashboard.stripe.com> 註冊，從帳號選單選「Switch to sandbox → Create sandbox」。
2. 在 sandbox 建立一個商品與每月收費的價格，記下價格 ID（`price_…`）。
3. 在 sandbox 的 API keys 頁面取得 secret key（`sk_test_…`）。
4. 到 [Checkout 設定](https://dashboard.stripe.com/settings/checkout#subscriptions)開啟「每位客戶只能有一筆訂閱」，並保留客戶入口網站的登入連結，關掉登入連結會讓這個限制失效。
5. 到 Customer portal 設定按一次儲存，管理訂閱的頁面才有設定可以用。
6. 有公開的 HTTPS 網址之後，在 Workbench 的 Webhooks 新增 `https://<網域>/api/webhooks/stripe`，格式選 **Snapshot**，事件選 `customer.subscription.created`、`updated`、`deleted`，記下 signing secret（`whsec_…`）。

對應的環境變數是 `STRIPE_SECRET_KEY`、`STRIPE_PRICE_ID`、`STRIPE_WEBHOOK_SECRET`，`STRIPE_URL` 是 `https://api.stripe.com`。

來源：[Sandboxes](https://docs.stripe.com/sandboxes)、[限制一筆訂閱](https://docs.stripe.com/payments/checkout/limit-subscriptions)、[Webhooks](https://docs.stripe.com/webhooks)、[Customer portal](https://docs.stripe.com/customer-management/integrate-customer-portal)
