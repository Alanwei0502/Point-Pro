package takeout

import "time"

// step 是取餐時間的間隔，從整點起算。
const step = 15 * time.Minute

// openHours 是某個星期幾的一段營業時間，以當地時間從午夜起算的分鐘數表示。
type openHours struct {
	weekday       time.Weekday
	opens, closes int
}

// rules 是一家門市接外帶的規則。
type rules struct {
	zone  *time.Location
	lead  time.Duration // 從開始做到可以取餐
	hours []openHours   // 依開始的時間排列
}

// times 列出今天還可以選的取餐時間。營業時間內才有人做，所以最早是開店之後再過 lead；最晚是打烊的時候。
func (r rules) times(now time.Time) []time.Time {
	year, month, date := now.In(r.zone).Date()
	// 不能用「午夜加上幾小時」計算：日光節約時間切換的那天不是 24 小時。
	at := func(minutes int) time.Time { return time.Date(year, month, date, 0, minutes, 0, 0, r.zone) }
	every := int(step / time.Minute)
	times := []time.Time{}
	for _, h := range r.hours {
		if h.weekday != at(0).Weekday() {
			continue
		}
		earliest := at(h.opens)
		if now.After(earliest) {
			earliest = now
		}
		earliest = earliest.Add(r.lead)
		for m := (h.opens + every - 1) / every * every; m <= h.closes; m += every {
			if t := at(m); !t.Before(earliest) {
				times = append(times, t)
			}
		}
	}
	return times
}
