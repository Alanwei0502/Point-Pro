# 金流的帳號與選擇

程式目前只用模擬的服務測過（`internal/devlinepay`、`internal/devstripe`）。要接真正的測試環境，得先由人申請帳號。
內容依照 2026 年 12 月的官方文件，連結附在每一節。

| 服務 | 用途 | 現在能不能申請 |
|---|---|---|
| LINE Pay sandbox | 顧客在店裡付款，款項進入各門市自己的帳戶 | 可以 |
| 訂閱收費 | 品牌付月費給 Point-Pro | 不用 Stripe，建議改用綠界；測試不用申請 |

申請到的密鑰不要貼在聊天、issue 或 commit 裡。

## LINE Pay sandbox

1. 開啟 <https://developers-pay.line.me/sandbox>，按「Apply for a sandbox account」。表單如果要選類型與國家，選**線上付款（Online）**與台灣。
   一個 email 只能申請一個，線上與線下只能擇一。
2. 用收到的帳號登入 LINE Pay 商家中心。
3. 到「Developer Tools → Manage Link Key」（管理連結金鑰）按 View，輸入寄到 email 的驗證碼，就會看到 Channel ID 與 Channel Secret Key。
4. 準備一支有登入 LINE 個人帳號的手機，測試付款時要用。

申請到之後，在門市的「設定 → LINE Pay」填入 Channel ID 與 Channel Secret，並把 `LINE_PAY_URL` 改成 `https://sandbox-api-pay.line.me`。QA 已經設定成 sandbox，prod 是正式的 LINE Pay（`infra/envs/*/app/main.tf`）。

**要在測試時確認的事**，官方文件沒有寫：

- 付款後回到店家的網址能不能用 `http` 或 `localhost`。
- sandbox 完成付款時會不會真的扣款。先用最小的金額。
- 主機的 IP 需不需要先登記。文件只提到線下付款的 API。

### 門市正式收款

每家門市要自己[申請成為合作商店](https://pay.line.me/portal/tw/merchant-apply/)：

- **公司或行號**：登記文件、負責人身分證、與登記名稱相同的存摺。
- **個人商店**：負責人身分證、本人的存摺、店面照片與價目表。有統一編號的店不能用個人商店申請。

來源：[Sandbox](https://developers-pay.line.me/sandbox)、[FAQ](https://developers-pay.line.me/faq)、[合作商店申請](https://pay.line.me/portal/tw/merchant-apply/)

## 訂閱收費：不使用 Stripe

[Stripe 支援的國家](https://stripe.com/global)沒有台灣，台灣的公司或個人不能開通正式收款，所以**決定不使用**。
程式裡現有的 Stripe 串接還在，但正式環境的密鑰只有佔位的值（`infra/modules/persistent/settings.tf`），付費方案不能訂閱。替代的金流確定後會整個換掉。

### 建議：綠界的信用卡定期定額

| | 綠界 |
|---|---|
| 開發與測試 | 官方公開共用的測試商店與測試卡號，**不用申請就能開始** |
| 正式收款 | 註冊一般賣家並通過審核。30 天收款上限：個人 20 萬元、商務 50 萬元 |
| 費用 | 一般賣家國內信用卡 2.75%（最低 5 元），每筆另加 1 元處理費，沒有月費 |
| 卡號 | 顧客在綠界的頁面輸入，我們不會碰到 |

和 Stripe 不同、會影響設計的地方：

- **沒有管理頁面**：看方案、取消訂閱的畫面要自己做。
- **不能換卡、不能改金額**：API 只有取消與補授權。換卡或調整月費，要取消後重新訂閱。
- **每一期只通知一次**：漏掉就不會再送，要另外定期向綠界查詢。
- **扣款失敗六次就自動取消**，第一次授權就失敗則不會成立。
- **取消後不能恢復**，要重新訂閱。

藍新與 TapPay 還沒有比較：藍新的文件網站擋掉自動讀取，TapPay 的公開首頁沒有寫定期扣款的方式。

來源：[測試介接資訊](https://developers.ecpay.com.tw/2856/)、[定期定額](https://developers.ecpay.com.tw/2868/)、[取消與補授權](https://developers.ecpay.com.tw/2900/)、[付款結果通知](https://developers.ecpay.com.tw/5631/)、[查詢](https://developers.ecpay.com.tw/2892/)、[費率](https://www.ecpay.com.tw/Business/payment_fees)
