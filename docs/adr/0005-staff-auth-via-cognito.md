# 後台登入交給 Amazon Cognito（OIDC），門市營運用裝置綁定加員工編號與 PIN

驗證分成兩層。

**後台（Cognito）**：管理者與店長用 Cognito 登入，所有品牌共用一個 user pool。Cognito 只回答「這個人是誰」（email、密碼、MFA），不使用簡訊；「這個人在哪個品牌擔任什麼角色、被指派到哪些門市」存在自家資料庫的成員資料（以 Cognito `sub` 對應），所以一個人可以屬於多個品牌；唯一放在 Cognito 群組的角色是平台管理者。開放自行註冊讓品牌老闆自助開店，註冊後在建立或受邀加入品牌之前沒有任何權限。管理者強制 TOTP MFA。Next.js 以 BFF 模式走 Authorization Code + PKCE，token 只放在 HttpOnly cookie；Go API 用 JWKS 驗證 access token，再查成員資料授權。

**門市營運（自建）**：管理者或店長以 Cognito 登入一次，把一台門市裝置綁定到某家門市，取得長期有效、可撤銷的裝置憑證；之後在這台裝置上，成員用「員工編號 + 6 位數 PIN」切換操作人員。店員沒有 Cognito 帳號，由店長直接建立。PIN 以 argon2id 雜湊，連錯 5 次鎖 15 分鐘；PIN 只在已綁定的裝置上有效，單獨拿到員工編號與 PIN 無法從其他電腦登入。敏感操作（作廢帳單、未付款離開）需要店長以上在同一台裝置輸入自己的員工編號與 PIN 做主管授權，稽核紀錄同時記下操作者與核准者。

選 Cognito 是因為每月 10,000 MAU 內永久免費、最容易出錯的密碼與暴力破解防護交給專門服務，而 OIDC 是標準協定，日後換 IdP 主要只改設定。PIN 這一層之所以自建，是因為店員每天在同一台平板上頻繁切換，輸入 email 不實際；這也是 Square、Toast 等 POS 的標準做法。

## Considered Options

- **全部自建（argon2id + PostgreSQL session）**：能練到驗證的底層細節，但後台的安全風險自負，也不是業界主流。
- **店員也用 Cognito，以 `{品牌}-{員工編號}` 當使用者名稱**：可以免輸入 email，但每次切換人員都要完整登入一次，一個人在多個品牌還會變成多個帳號。
- **Auth.js / Better Auth 等 Next.js 套件**：驗證邏輯會綁在 Next.js，Go API 無法獨立驗證身分。
