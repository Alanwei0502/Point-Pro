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
