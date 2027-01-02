package takeout

import (
	"slices"
	"testing"
	"time"
)

func TestTimes(t *testing.T) {
	zone := func(name string) *time.Location {
		z, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		return z
	}
	taipei, newYork := zone("Asia/Taipei"), zone("America/New_York")
	// 2026-12-30 是星期三。
	at := func(z *time.Location, hour, minute int) time.Time {
		return time.Date(2026, 12, 30, hour, minute, 0, 0, z)
	}
	lunch, dinner := openHours{time.Wednesday, 11 * 60, 14 * 60}, openHours{time.Wednesday, 17 * 60, 18 * 60}

	for name, c := range map[string]struct {
		zone  *time.Location
		lead  int
		hours []openHours
		now   time.Time
		want  []string
	}{
		"現在加上準備時間，往後進位到整格，最晚是打烊": {taipei, 30, []openHours{lunch}, at(taipei, 12, 7), []string{"12:45", "13:00", "13:15", "13:30", "13:45", "14:00"}},
		"剛好是整格就不用再等":             {taipei, 30, []openHours{lunch}, at(taipei, 13, 15), []string{"13:45", "14:00"}},
		"多一秒就要等下一格":              {taipei, 30, []openHours{lunch}, at(taipei, 13, 15).Add(time.Second), []string{"14:00"}},
		"開店前從開店加上準備時間開始":         {taipei, 30, []openHours{dinner}, at(taipei, 9, 0), []string{"17:30", "17:45", "18:00"}},
		"中午休息時只剩晚上":              {taipei, 45, []openHours{lunch, dinner}, at(taipei, 15, 0), []string{"17:45", "18:00"}},
		"兩段都還沒到":                 {taipei, 60, []openHours{{time.Wednesday, 11 * 60, 12 * 60}, dinner}, at(taipei, 8, 0), []string{"12:00", "18:00"}},
		"營業時間不是整格":               {taipei, 15, []openHours{{time.Wednesday, 11*60 + 10, 11*60 + 50}}, at(taipei, 9, 0), []string{"11:30", "11:45"}},
		"來不及在打烊前準備好":             {taipei, 30, []openHours{lunch}, at(taipei, 13, 31), nil},
		"公休日":                    {taipei, 30, []openHours{{time.Thursday, 11 * 60, 14 * 60}}, at(taipei, 12, 0), nil},
		// 紐約的星期三 13:00 是 UTC 的 18:00、台北的星期四。
		"以門市當地的日期為準": {newYork, 30, []openHours{lunch}, at(newYork, 13, 0).UTC(), []string{"13:30", "13:45", "14:00"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := rules{zone: c.zone, lead: time.Duration(c.lead) * time.Minute, hours: c.hours}
			var got []string
			for _, x := range r.times(c.now) {
				got = append(got, x.Format("15:04"))
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("預期 %v，實際 %v", c.want, got)
			}
		})
	}
}

// 紐約 2026-11-01 凌晨把時鐘往回撥一小時，那天有 25 小時。
func TestTimesOnDaylightSavingDay(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	r := rules{zone: zone, lead: 30 * time.Minute, hours: []openHours{{time.Sunday, 11 * 60, 12 * 60}}}
	got := r.times(time.Date(2026, 11, 1, 0, 30, 0, 0, zone))
	if len(got) != 3 || got[0].Format("15:04") != "11:30" {
		t.Errorf("應該從當地的 11:30 開始：%v", got)
	}
}
