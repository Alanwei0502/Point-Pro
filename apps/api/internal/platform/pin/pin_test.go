package pin

import (
	"strings"
	"testing"
)

func TestHashAndVerify(t *testing.T) {
	a, b := Hash("274913"), Hash("274913")
	if a == b {
		t.Error("salt 不同，同一個 PIN 的雜湊值也要不同")
	}
	if strings.Contains(a, "274913") {
		t.Error("雜湊值裡不能看到 PIN")
	}
	for in, want := range map[string]bool{"274913": true, "274914": false, "": false} {
		if got, err := Verify(a, in); err != nil || got != want {
			t.Errorf("Verify(%q) = %v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "274913", "$argon2id$v=19$m=x$a$b", strings.Replace(a, "argon2id", "argon2i", 1)} {
		if ok, err := Verify(bad, "274913"); ok || err == nil {
			t.Errorf("格式不正確應該回傳錯誤：%q", bad)
		}
	}
}

func TestCheck(t *testing.T) {
	for _, bad := range []string{"000000", "123456", "987654"} {
		if Check(bad) == nil {
			t.Errorf("%s 太容易猜", bad)
		}
	}
	for _, ok := range []string{"274913", "123457", "112233", "901234"} {
		if err := Check(ok); err != nil {
			t.Errorf("%s 應該可以使用：%v", ok, err)
		}
	}
}
