# 後台登入交給 Amazon Cognito（OIDC），門市營運用裝置綁定加員工編號與 PIN

驗證分成兩層。

**後台（Cognito）**：管理者與店長用 Cognito 登入，所有品牌共用一個 user pool。Cognito 只回答「這個人是誰」（email、密碼、MFA），不使用簡訊；「這個人在哪個品牌擔任什麼角色、被指派到哪些門市」存在自家資料庫的成員資料（以 Cognito `sub` 對應），所以一個人可以屬於多個品牌；唯一放在 Cognito 群組的角色是平台管理者。開放自行註冊讓品牌老闆自助開店，註冊後在建立或受邀加入品牌之前沒有任何權限。管理者強制 TOTP MFA。Next.js 以 BFF 模式走 Authorization Code + PKCE，token 只放在 HttpOnly cookie；Go API 用 JWKS 驗證 access token，再查成員資料授權。

**門市營運（自建）**：管理者或店長以 Cognito 登入一次，把一台門市裝置綁定到某家門市，取得長期有效、可撤銷的裝置憑證；之後在這台裝置上，成員用「員工編號 + 6 位數 PIN」切換操作人員。店員沒有 Cognito 帳號，由店長直接建立。PIN 以 argon2id 雜湊，連錯 5 次鎖 15 分鐘；PIN 只在已綁定的裝置上有效，單獨拿到員工編號與 PIN 無法從其他電腦登入。敏感操作（作廢帳單、未付款離開）需要店長以上在同一台裝置輸入自己的員工編號與 PIN 做主管授權，稽核紀錄同時記下操作者與核准者。

選 Cognito 是因為每月 10,000 MAU 內永久免費、最容易出錯的密碼與暴力破解防護交給專門服務，而 OIDC 是標準協定，日後換 IdP 主要只改設定。PIN 這一層之所以自建，是因為店員每天在同一台平板上頻繁切換，輸入 email 不實際；這也是 Square、Toast 等 POS 的標準做法。

## 實作方式（2026-12，S1-2）

- **本機不連 Cognito**：`make dev` 會啟動 `apps/api/cmd/devidp`，一個行為和 Cognito 相同的登入服務，輸入任何 email 就能登入。兩者都是標準 OIDC，切換只改環境變數。它不檢查密碼，所以正式環境的映像檔不包含它。
- **access token 的檢查**：Cognito 的 access token 沒有 `aud`，改為核對 `client_id` 與 `token_use=access`；ID token 不能拿來呼叫 API。
- **哪些 API 要登入寫在 `openapi.yaml`**（`security: bearerAuth`），執行時依契約檢查，handler 不各自判斷。
- **「我屬於哪些品牌」**：這時還沒有選定品牌，RLS 會擋掉所有資料。用擁有者權限的 view `my_memberships`，只回傳 `app.user_sub` 本人的資料。
- **門市裝置的兩段憑證**（切片 4）：綁定時發一張長期的裝置憑證，只能用來輸入 PIN；PIN 正確後換到 12 小時的操作憑證，代表目前操作的人。兩張都放在 HttpOnly cookie，資料庫只存雜湊值。一台裝置同時只有一位操作者，換人時前一位的憑證立刻失效。
- **換人與閒置鎖定**：換人時可以點名字再輸入 PIN。名單只有在這台裝置上輸入過正確 PIN 的人，記在裝置的 cookie；不從 API 列出門市的店員，否則和「不分辨員工編號是否存在」互相矛盾。10 分鐘沒有人碰就結束操作，由瀏覽器判斷；伺服器端的上限仍是 12 小時。廚房的畫面不鎖定。
- **同一組門市 API 接受兩種登入方式**：契約裡列出 `bearerAuth` 與 `operatorAuth` 的 API，後台與門市裝置都能呼叫；成員、設定、裝置管理只列 `bearerAuth`，所以在裝置上做不到。用操作憑證時只能存取裝置所在的門市，管理者也一樣。
- **MFA 對整個 user pool 強制**：Cognito 不能依我們資料庫裡的角色決定，所以店長也需要 TOTP，不只管理者。
- **離開所有品牌之後刪除帳號**（2027-01，[S12-16](https://github.com/Alanwei0502/takotable/issues/247)）：移除成員滿 7 天、而且不屬於任何品牌時，由 API 刪除 Cognito 帳號。等 7 天是為了移除錯人時可以重新邀請。主機的 IAM 權限用 user pool 的 `Environment` 標籤限制，QA 刪不到 prod 的帳號。

## Considered Options

- **全部自建（argon2id + PostgreSQL session）**：能練到驗證的底層細節，但後台的安全風險自負，也不是業界主流。
- **店員也用 Cognito，以 `{品牌}-{員工編號}` 當使用者名稱**：可以免輸入 email，但每次切換人員都要完整登入一次，一個人在多個品牌還會變成多個帳號。
- **Auth.js / Better Auth 等 Next.js 套件**：驗證邏輯會綁在 Next.js，Go API 無法獨立驗證身分。
