# 店員登入交給 Amazon Cognito（OIDC），Go 只驗證 JWT

店員與管理者的身分（email、密碼、MFA、群組 `staff` / `admin`）由 Cognito user pool 管理：關閉自行註冊、由管理者邀請，管理者強制 TOTP MFA、不使用簡訊。Next.js 以 BFF 模式走 Authorization Code + PKCE，token 只放在 HttpOnly cookie；Go API 用 JWKS 驗證 access token 並依群組授權。店員的業務資料存在自家的 `Staff` 資料表，以 Cognito `sub` 對應。Cognito 在每月 10,000 MAU 內永久免費，且密碼雜湊、暴力破解防護這類最容易出錯的部分交給專門服務；OIDC 是標準協定，日後要換 IdP 主要只改設定。

## Considered Options

- **自建（argon2id + PostgreSQL session）**：能練到驗證的底層細節，但安全風險自負，也不是業界主流做法。
- **Auth.js / Better Auth 等 Next.js 套件**：驗證邏輯會綁在 Next.js，Go API 無法獨立驗證身分。
