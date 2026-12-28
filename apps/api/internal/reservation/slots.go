package reservation

import (
	"slices"
	"time"
)

// 線上訂位最晚要在開始前多久送出，門市才來得及準備。
const minLead = 30 * time.Minute

// openHours 是某個星期幾的一段營業時間，以當地時間從午夜起算的分鐘數表示。
type openHours struct {
	weekday       time.Weekday
	opens, closes int
}

// rules 是一家門市的營業規則。時段由它推導出來，不存進資料庫。
type rules struct {
	zone        *time.Location
	slot        time.Duration
	dining      time.Duration
	bookingDays int
	hours       []openHours
}

// day 是日曆上的某一天，不含時間與時區。
type day struct {
	year  int
	month time.Month
	day   int
}

func dayOf(t time.Time) day {
	y, m, d := t.Date()
	return day{y, m, d}
}

// at 是這一天在 zone 的午夜之後 minutes 分鐘。
func (d day) at(minutes int, zone *time.Location) time.Time {
	return time.Date(d.year, d.month, d.day, 0, minutes, 0, 0, zone)
}

func (d day) addDays(n int) day {
	return dayOf(time.Date(d.year, d.month, d.day+n, 0, 0, 0, 0, time.UTC))
}

func (d day) before(other day) bool {
	return d.at(0, time.UTC).Before(other.at(0, time.UTC))
}

// slotsOn 列出某一天所有的時段開始時間。用餐時間要在打烊前結束。
func (r rules) slotsOn(d day) []time.Time {
	weekday := d.at(0, time.UTC).Weekday()
	step, dining := int(r.slot/time.Minute), int(r.dining/time.Minute)
	var slots []time.Time
	for _, h := range r.hours {
		if h.weekday != weekday {
			continue
		}
		for m := h.opens; m+dining <= h.closes; m += step {
			slots = append(slots, d.at(m, r.zone))
		}
	}
	slices.SortFunc(slots, time.Time.Compare)
	return slots
}

// isSlot 確認 start 真的是一個時段的開始，不能只相信前端傳來的時間。
func (r rules) isSlot(start time.Time) bool {
	return slices.ContainsFunc(r.slotsOn(dayOf(start.In(r.zone))), start.Equal)
}

// onlineRange 是顧客現在可以線上訂位的第一天與最後一天。
func (r rules) onlineRange(now time.Time) (first, last day) {
	first = dayOf(now.In(r.zone))
	return first, first.addDays(r.bookingDays)
}

// onlineBookable 判斷顧客現在能不能線上訂 start 這個時段。
func (r rules) onlineBookable(start, now time.Time) bool {
	_, last := r.onlineRange(now)
	return !start.Before(now.Add(minLead)) && !last.before(dayOf(start.In(r.zone)))
}

// staffBookableFrom 是成員現在還可以代訂的最早時間：剛開始不久的時段也可以，例如客人已經到門口才打電話。
func (r rules) staffBookableFrom(now time.Time) time.Time {
	return now.Add(-r.slot)
}

// weekOf 是 d 所在那一週的星期一。
func weekOf(d day) day {
	weekday := int(d.at(0, time.UTC).Weekday())
	return d.addDays(-(weekday + 6) % 7)
}
