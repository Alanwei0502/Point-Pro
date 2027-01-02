package offline

import (
	"testing"
	"time"
)

func TestHappenedAt(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 20, 0, 0, 0, time.UTC)
	bound := now.AddDate(0, -1, 0)
	for name, c := range map[string]struct{ at, sentAt, want time.Time }{
		"時鐘準":     {now.Add(-time.Hour), now, now.Add(-time.Hour)},
		"快了一小時":   {now, now.Add(time.Hour), now.Add(-time.Hour)},
		"慢了一天":    {now.AddDate(0, 0, -1).Add(-time.Hour), now.AddDate(0, 0, -1), now.Add(-time.Hour)},
		"超過七天才補傳": {now.AddDate(0, 0, -9), now, now.AddDate(0, 0, -9)},
		"上傳前才把快的時鐘校正回來":  {now.Add(30 * time.Minute), now, now},
		"電池沒電，時鐘回到 1970": {time.Unix(60, 0), now, now},
	} {
		if got := happenedAt(c.at, c.sentAt, now, bound); !got.Equal(c.want) {
			t.Errorf("%s：預期 %v，收到 %v", name, c.want, got)
		}
	}
}
