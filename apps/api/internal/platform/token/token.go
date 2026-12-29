// Package token 產生放在連結裡的一次性或長期憑證（邀請連結、點餐 QR code⋯）。
//
// 拿連結的人不一定登入過，API 不知道要設定哪個品牌，而 RLS 沒有品牌就查不到任何資料。
// 所以把品牌 ID 編在 token 裡：先解出品牌，再到那個品牌裡找，不需要繞過 RLS。
// 品牌 ID 不是秘密；安全性來自後面的 32 bytes 亂數。
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"

	"github.com/google/uuid"
)

const secretSize = 32

// ErrMalformed 代表這個字串不是我們產生的 token。
var ErrMalformed = errors.New("token 格式不正確")

// New 產生 brandID 的 token。token 只在這時拿得到，資料庫只存 hash。
func New(brandID uuid.UUID) (token string, hash []byte) {
	secret := make([]byte, secretSize)
	// crypto/rand.Read 保證成功，系統拿不到亂數時會直接中止程式。
	_, _ = rand.Read(secret)
	return encode(brandID, secret)
}

// FromRequest 由請求的識別碼推導出 token：同一個請求重送時得到同一個 token，不用把 token 存進資料庫。
// 識別碼要是亂數，而且不能存下來或寫進 log，拿到它就等於拿到 token。
func FromRequest(brandID, requestID uuid.UUID) (token string, hash []byte) {
	return encode(brandID, sum(append([]byte("request:"), requestID[:]...)))
}

func encode(brandID uuid.UUID, secret []byte) (token string, hash []byte) {
	raw := append(brandID[:], secret...)
	return base64.RawURLEncoding.EncodeToString(raw), sum(raw)
}

// Parse 解出 token 屬於哪個品牌，以及用來查資料庫的 hash。
// 只檢查格式，token 是否有效要由資料庫判斷。
func Parse(token string) (brandID uuid.UUID, hash []byte, err error) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != len(brandID)+secretSize {
		return uuid.Nil, nil, ErrMalformed
	}
	copy(brandID[:], raw)
	if brandID == uuid.Nil {
		return uuid.Nil, nil, ErrMalformed
	}
	return brandID, sum(raw), nil
}

// 用 SHA-256 就夠，不需要 argon2：輸入是 32 bytes 亂數，不像密碼可以用猜的。
func sum(raw []byte) []byte {
	h := sha256.Sum256(raw)
	return h[:]
}
