package secretbox

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func box(t *testing.T, fill byte) *Box {
	t.Helper()
	b, err := New(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{fill}, KeySize)))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSealAndOpen(t *testing.T) {
	b := box(t, 1)
	owner := []byte("location-a")
	sealed := b.Seal("channel-secret", owner)
	if bytes.Contains(sealed, []byte("channel-secret")) {
		t.Fatal("密文裡看得到原文")
	}
	if bytes.Equal(sealed, b.Seal("channel-secret", owner)) {
		t.Error("同樣的內容每次加密的結果應該不同")
	}
	if got, err := b.Open(sealed, owner); err != nil || got != "channel-secret" {
		t.Errorf("解密結果不正確：%q %v", got, err)
	}

	tampered := bytes.Clone(sealed)
	tampered[len(tampered)-1] ^= 1
	for name, open := range map[string]func() (string, error){
		"別的門市":  func() (string, error) { return b.Open(sealed, []byte("location-b")) },
		"別的金鑰":  func() (string, error) { return box(t, 2).Open(sealed, owner) },
		"內容被改過": func() (string, error) { return b.Open(tampered, owner) },
		"空的內容":  func() (string, error) { return b.Open(nil, owner) },
	} {
		if _, err := open(); err == nil {
			t.Errorf("%s應該解不開", name)
		}
	}
}

func TestNewRejectsBadKey(t *testing.T) {
	for _, key := range []string{"", "not base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := New(key); err == nil {
			t.Errorf("金鑰 %q 應該被拒絕", key)
		}
	}
}
