package sheet_test

import (
	"bytes"
	"testing"

	"github.com/Alanwei0502/takotable/apps/api/internal/platform/sheet"
)

func TestText(t *testing.T) {
	for in, want := range map[string]string{
		"":                    "",
		"鮭魚":                  "鮭魚",
		"120":                 "120",
		"半糖 1/2":              "半糖 1/2",
		"=1+1":                "'=1+1",
		"+886":                "'+886",
		"＝1":                  "'＝1",
		"0912345678":          "'0912345678",
		"007":                 "'007",
		"2026010112345678910": "'2026010112345678910",
		"1-2":                 "'1-2",
		"1/2":                 "'1/2",
		"2026-01-02":          "'2026-01-02",
		"1/2/2026":            "'1/2/2026",
		"0912-345-678":        "0912-345-678",
		"12:30":               "'12:30",
	} {
		if got := sheet.Text(in); got != want {
			t.Errorf("%q 應該變成 %q，實際 %q", in, want, got)
		}
	}
}

func TestWriterOpensInExcel(t *testing.T) {
	var out bytes.Buffer
	w, err := sheet.NewWriter(&out, "門市", "備註")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Write([]string{"總店", "不要辣, 謝謝"}); err != nil {
		t.Fatal(err)
	}
	w.Flush()
	if want := "\ufeff門市,備註\r\n總店,\"不要辣, 謝謝\"\r\n"; out.String() != want {
		t.Errorf("預期 %q，實際 %q", want, out.String())
	}
}
