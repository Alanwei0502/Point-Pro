package token

import (
	"bytes"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestRoundTrip(t *testing.T) {
	brandID := uuid.New()
	tok, hash := New(brandID)
	gotID, gotHash, err := Parse(tok)
	if err != nil || gotID != brandID || !bytes.Equal(gotHash, hash) {
		t.Errorf("解析結果不一致：%v %v", gotID, err)
	}
	if other, _ := New(brandID); other == tok {
		t.Error("每次都應該產生不同的 token")
	}
}

func TestParseRejectsMalformed(t *testing.T) {
	tok, _ := New(uuid.New())
	nilBrand, _ := New(uuid.Nil)
	for _, bad := range []string{"", "x", tok[:len(tok)-4], tok + "AAAA", strings.Repeat("!", len(tok)), nilBrand} {
		if _, _, err := Parse(bad); err == nil {
			t.Errorf("%q 應該被拒絕", bad)
		}
	}
}

func TestFromRequest(t *testing.T) {
	brand, request := uuid.New(), uuid.New()
	tok, hash := FromRequest(brand, request)

	if again, _ := FromRequest(brand, request); again != tok {
		t.Errorf("同一個請求應該得到同一個 token：%s、%s", tok, again)
	}
	if got, parsed, err := Parse(tok); err != nil || got != brand || !bytes.Equal(parsed, hash) {
		t.Errorf("解出來的品牌或 hash 不正確：%v %v", got, err)
	}
	for name, other := range map[string]func() (string, []byte){
		"別的請求": func() (string, []byte) { return FromRequest(brand, uuid.New()) },
		"別的品牌": func() (string, []byte) { return FromRequest(uuid.New(), request) },
	} {
		if got, _ := other(); got == tok {
			t.Errorf("%s不能得到同一個 token", name)
		}
	}
}
