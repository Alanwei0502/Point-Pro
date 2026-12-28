// Package secretbox 加密要存進資料庫的密鑰，例如門市的 LINE Pay channel secret。
//
// 密碼可以只存 hash，但這些密鑰之後要拿來簽章，必須能還原，所以用對稱加密。
// 金鑰不在資料庫裡（正式環境在 SSM），資料庫或備份外洩時拿不到內容。
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
)

// KeySize 是金鑰的長度，對應 AES-256。
const KeySize = 32

// Box 用一把金鑰加密與解密。
type Box struct{ aead cipher.AEAD }

// New 用 base64 編碼的 32 bytes 金鑰建立 Box。
func New(encodedKey string) (*Box, error) {
	key, err := base64.StdEncoding.DecodeString(encodedKey)
	if err != nil || len(key) != KeySize {
		return nil, fmt.Errorf("金鑰必須是 %d bytes 的 base64", KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("建立 AES 失敗：%w", err)
	}
	// 每次加密都用新的亂數 nonce，放在密文前面。
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fmt.Errorf("建立 AES-GCM 失敗：%w", err)
	}
	return &Box{aead: aead}, nil
}

// Seal 加密 plaintext。owner 不會加密，但解密時要給一樣的值：
// 把密文搬到別的門市就解不開，不能拿來冒用。
func (b *Box) Seal(plaintext string, owner []byte) []byte {
	return b.aead.Seal(nil, nil, []byte(plaintext), owner)
}

// Open 解密。內容被改過、owner 不同或金鑰不同都會失敗。
func (b *Box) Open(sealed, owner []byte) (string, error) {
	plaintext, err := b.aead.Open(nil, nil, sealed, owner)
	if err != nil {
		return "", errors.New("密鑰解密失敗")
	}
	return string(plaintext), nil
}
