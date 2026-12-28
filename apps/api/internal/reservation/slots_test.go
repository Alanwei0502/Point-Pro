package reservation

import (
	"slices"
	"testing"
	"time"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	z, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func clock(times []time.Time) []string {
	var out []string
	for _, x := range times {
		out = append(out, x.Format("15:04"))
	}
	return out
}

func TestSlotsOn(t *testing.T) {
	r := rules{
		zone: zone(t, "Asia/Taipei"), slot: 30 * time.Minute, dining: 90 * time.Minute, bookingDays: 30,
		hours: []openHours{
			{time.Wednesday, 17 * 60, 20 * 60}, // 故意不照順序
			{time.Wednesday, 11*60 + 30, 13*60 + 30},
			{time.Thursday, 11 * 60, 12 * 60}, // 比用餐時間短
		},
	}
	wednesday := day{2026, time.December, 30}

	got := r.slotsOn(wednesday)
	// 最後一個時段加上 90 分鐘剛好是打烊時間。
	if want := []string{"11:30", "12:00", "17:00", "17:30", "18:00", "18:30"}; !slices.Equal(clock(got), want) {
		t.Errorf("預期 %v，實際 %v", want, clock(got))
	}
	if want := time.Date(2026, 12, 30, 3, 30, 0, 0, time.UTC); !got[0].Equal(want) {
		t.Errorf("台北 11:30 應該是 %v，實際 %v", want, got[0].UTC())
	}
	if s := r.slotsOn(wednesday.addDays(1)); len(s) != 0 {
		t.Errorf("營業時間比用餐時間短，不應該有時段：%v", clock(s))
	}
	if s := r.slotsOn(wednesday.addDays(2)); len(s) != 0 {
		t.Errorf("公休日不應該有時段：%v", clock(s))
	}
}

// 有日光節約時間的地方，一年有兩天不是 24 小時，不能用「午夜加上幾小時」計算。
func TestSlotsOnDaylightSavingDay(t *testing.T) {
	r := rules{
		zone: zone(t, "America/New_York"), slot: time.Hour, dining: time.Hour, bookingDays: 30,
		hours: []openHours{{time.Sunday, 18 * 60, 20 * 60}},
	}
	// 2026-03-08 凌晨 2 點直接跳到 3 點。
	if got, want := clock(r.slotsOn(day{2026, time.March, 8})), []string{"18:00", "19:00"}; !slices.Equal(got, want) {
		t.Errorf("預期 %v，實際 %v", want, got)
	}
}

func TestIsSlot(t *testing.T) {
	r := rules{
		zone: zone(t, "Asia/Taipei"), slot: 30 * time.Minute, dining: time.Hour, bookingDays: 30,
		hours: []openHours{{time.Wednesday, 0, 2 * 60}},
	}
	// 台北星期三 00:30 是 UTC 的星期二 16:30：星期幾要用門市的時區判斷。
	if !r.isSlot(time.Date(2026, 12, 29, 16, 30, 0, 0, time.UTC)) {
		t.Error("應該是有效的時段")
	}
	for _, bad := range []time.Time{
		time.Date(2026, 12, 29, 16, 40, 0, 0, time.UTC),
		time.Date(2026, 12, 29, 17, 30, 0, 0, time.UTC), // 01:30 開始會超過 02:00 打烊
		time.Date(2026, 12, 30, 16, 30, 0, 0, time.UTC),
	} {
		if r.isSlot(bad) {
			t.Errorf("%v 不應該是有效的時段", bad)
		}
	}
}

func TestOnlineBookable(t *testing.T) {
	r := rules{zone: zone(t, "Asia/Taipei"), bookingDays: 7}
	now := time.Date(2026, 12, 28, 23, 0, 0, 0, r.zone)
	for _, c := range []struct {
		start time.Time
		want  bool
	}{
		{now.Add(minLead - time.Second), false},
		{now.Add(minLead), true},
		{time.Date(2027, 1, 4, 20, 0, 0, 0, r.zone), true},  // 第 7 天
		{time.Date(2027, 1, 5, 11, 0, 0, 0, r.zone), false}, // 第 8 天
	} {
		if got := r.onlineBookable(c.start, now); got != c.want {
			t.Errorf("%v：預期 %v", c.start, c.want)
		}
	}
}

func TestWeekOf(t *testing.T) {
	monday := day{2026, time.December, 28}
	for n := range 7 {
		if got := weekOf(monday.addDays(n)); got != monday {
			t.Errorf("%v：預期 %v，實際 %v", monday.addDays(n), monday, got)
		}
	}
	if got := weekOf(monday.addDays(-1)); got != monday.addDays(-7) {
		t.Errorf("星期日屬於前一週：%v", got)
	}
}
