# 店員登入交給 Amazon Cognito（OIDC），Go 只驗證 JWT

所有店家共用一個 Cognito user pool，Cognito 只回答「這個人是誰」（email、密碼、MFA），不使用簡訊。「這個人在哪家店擔任什麼角色」存在自家資料庫的成員資料（以 Cognito `sub` 對應），所以一個人可以同時屬於多家店；唯一放在 Cognito 群組的角色是平台管理者。開放自行註冊，讓店家老闆能自助開店；註冊後在建立或受邀加入店家之前沒有任何權限，店員則由該店的管理者邀請。管理者強制 TOTP MFA。Next.js 以 BFF 模式走 Authorization Code + PKCE，token 只放在 HttpOnly cookie；Go API 用 JWKS 驗證 access token，再查成員資料授權。Cognito 在每月 10,000 MAU 內永久免費，且密碼雜湊、暴力破解防護這類最容易出錯的部分交給專門服務；OIDC 是標準協定，日後要換 IdP 主要只改設定。

## Considered Options

- **自建（argon2id + PostgreSQL session）**：能練到驗證的底層細節，但安全風險自負，也不是業界主流做法。
- **Auth.js / Better Auth 等 Next.js 套件**：驗證邏輯會綁在 Next.js，Go API 無法獨立驗證身分。
