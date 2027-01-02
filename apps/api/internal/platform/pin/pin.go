// Package pin 處理門市裝置用的 6 位數 PIN：用 argon2id 雜湊與比對。
package pin

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// OWASP 建議的最低參數：每次比對使用 19 MiB 記憶體。PIN 只有一百萬種可能，
// 雜湊擋不住資料庫外洩後的暴力破解，只能拖慢；真正的防線是連錯鎖定與裝置憑證。
const (
	memory  = 19 * 1024 // KiB
	time    = 2
	threads = 1
	saltLen = 16
	keyLen  = 32
)

// Hash 產生可以存進資料庫的字串，格式和其他 argon2 函式庫相同。
// 參數一起存下來，之後調高參數時舊的 PIN 仍然能比對。
func Hash(pin string) string {
	salt := make([]byte, saltLen)
	_, _ = rand.Read(salt) // 保證成功，見 crypto/rand 的說明
	key := argon2.IDKey([]byte(pin), salt, time, memory, threads, keyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, time, threads,
		b64.EncodeToString(salt), b64.EncodeToString(key))
}

// Verify 比對 pin 與 Hash 的結果。
func Verify(encoded, pin string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("PIN 的雜湊格式不正確")
	}
	var version int
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("不支援的 argon2 版本")
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false, fmt.Errorf("PIN 的雜湊參數不正確：%w", err)
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("PIN 的 salt 不正確：%w", err)
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("PIN 的雜湊值不正確：%w", err)
	}
	got := argon2.IDKey([]byte(pin), salt, t, m, p, uint32(len(want))) //nolint:gosec // 長度固定是 32
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// Check 拒絕最容易被猜到的 PIN：六個數字都相同，或連續遞增、遞減。
func Check(pin string) error {
	step := int(pin[1]) - int(pin[0])
	if step < -1 || step > 1 {
		return nil
	}
	for i := 1; i < len(pin); i++ {
		if int(pin[i])-int(pin[i-1]) != step {
			return nil
		}
	}
	return apierr.Invalid("pin_too_simple", "PIN is too easy to guess")
}
