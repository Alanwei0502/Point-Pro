package httpserver

import (
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	l := newRateLimiter(2, time.Hour)
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

	for i, want := range []bool{true, true, false} {
		if got := l.allow("a", now); got != want {
			t.Errorf("第 %d 次：預期 %v", i+1, want)
		}
	}
	if !l.allow("b", now) {
		t.Error("別人不受影響")
	}
	if l.allow("a", now.Add(59*time.Minute)) {
		t.Error("時間還沒到，應該繼續擋")
	}
	if !l.allow("a", now.Add(time.Hour)) {
		t.Error("一小時後應該重新計算")
	}
	if len(l.counters) != 1 {
		t.Errorf("過期的紀錄應該清掉，還有 %d 筆", len(l.counters))
	}
}

func TestIPKey(t *testing.T) {
	for ip, want := range map[string]string{
		"203.0.113.7":            "203.0.113.7",
		"::ffff:203.0.113.7":     "203.0.113.7",
		"2001:db8:1:2:aaaa::1":   "2001:db8:1:2::/64",
		"2001:db8:1:2:bbbb::9":   "2001:db8:1:2::/64",
		"2001:db8:1:3:aaaa::1":   "2001:db8:1:3::/64",
		"not an address at all!": "not an address at all!",
	} {
		if got := ipKey(ip); got != want {
			t.Errorf("%s：預期 %s，收到 %s", ip, want, got)
		}
	}
}
