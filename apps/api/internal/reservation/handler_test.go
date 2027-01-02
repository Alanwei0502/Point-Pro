package reservation_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
	"github.com/Alanwei0502/takotable/apps/api/internal/reservation"
)

const (
	amy  = "amy@example.com" // sushi-go 的管理者
	ben  = "ben@example.com" // 另一個品牌的管理者
	main = "/brands/sushi-go/locations/main"
	shop = "/shops/sushi-go/locations/main"
)

type fixture struct{ *apitest.API }

// setup 建立每天 11:00–21:00 營業、用餐 90 分鐘、有 A1（2 人）與 A2（4 人）兩張桌子的門市。
func setup(t *testing.T) fixture {
	t.Helper()
	f := fixture{apitest.New(t)}
	for owner, slug := range map[string]string{amy: "sushi-go", ben: "ben-shop"} {
		apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands", As: owner, Body: apigen.NewBrand{
			Slug: slug, Name: slug, DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"},
		}})
	}
	apitest.Want[any](t, f.API, http.StatusNoContent, saveRules(everyDay("11:00", "21:00")))
	f.AddTable(t, main, amy, "A1", 2)
	f.AddTable(t, main, amy, "A2", 4)
	return f
}

func everyDay(opens, closes string) []apigen.OpeningHours {
	var hours []apigen.OpeningHours
	for d := range 7 {
		hours = append(hours, apigen.OpeningHours{Weekday: d, OpensAt: opens, ClosesAt: closes})
	}
	return hours
}

func saveRules(hours []apigen.OpeningHours) apitest.Request {
	return apitest.Request{Method: "PUT", Path: main + "/booking-rules", As: amy, Body: apigen.BookingRulesInput{
		SlotMinutes: 30, DiningMinutes: 90, BookingDays: 30, Hours: hours,
	}}
}

// tomorrow 是門市當地明天的 hour 點。
func tomorrow(t *testing.T, hour, minute int) time.Time {
	t.Helper()
	taipei, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	y, m, d := time.Now().In(taipei).Date()
	return time.Date(y, m, d+1, hour, minute, 0, 0, taipei)
}

func guest(at time.Time, party int) apitest.Request {
	return apitest.Request{Method: "POST", Path: shop + "/reservations", Body: apigen.GuestReservationInput{
		RequestId: uuid.New(), StartsAt: at, PartySize: party, Name: "王小明", Phone: "0912-345-678", Email: "guest@example.com", Locale: apigen.ZhTW,
	}}
}

func (f fixture) book(t *testing.T, at time.Time, party int) string {
	t.Helper()
	return apitest.Want[apigen.ReservationToken](t, f.API, http.StatusCreated, guest(at, party)).Token
}

func (f fixture) available(t *testing.T, at time.Time, party string) bool {
	t.Helper()
	day := apitest.Want[apigen.BookingDay](t, f.API, http.StatusOK, apitest.Request{
		Method: "GET", Path: shop + "/booking?partySize=" + party + "&date=" + apitest.Date(at),
	})
	for _, s := range day.Slots {
		if s.StartsAt.Equal(at) {
			return s.Available
		}
	}
	t.Fatalf("找不到 %v 的時段：%+v", at, day.Slots)
	return false
}

func (f fixture) list(t *testing.T, at time.Time) []apigen.Reservation {
	t.Helper()
	return apitest.Want[apigen.ReservationDay](t, f.API, http.StatusOK, apitest.Request{
		Method: "GET", Path: main + "/reservations?date=" + apitest.Date(at), As: amy,
	}).Reservations
}

func withToken(path, token string) apitest.Request {
	return apitest.Request{Method: "POST", Path: "/reservations/" + path, Body: apigen.ReservationToken{Token: token}}
}

func TestGuestReservation(t *testing.T) {
	f := setup(t)
	at := tomorrow(t, 18, 0)

	tok := f.book(t, at, 3)

	t.Run("分配坐得下的最小桌位", func(t *testing.T) {
		list := f.list(t, at)
		if len(list) != 1 || !slices.Equal(list[0].Tables, []string{"A2"}) || !list[0].EndsAt.Equal(at.Add(90*time.Minute)) {
			t.Fatalf("訂位不正確：%+v", list)
		}
	})

	t.Run("確認信有連結，時間是門市的時區，不含顧客填的姓名", func(t *testing.T) {
		mail := f.Mail.Take()
		if len(mail) != 1 || mail[0].To != "guest@example.com" ||
			!strings.Contains(mail[0].Text, "http://sushi-go.takotable.test/r/"+tok) || !strings.Contains(mail[0].Text, "18:00") ||
			strings.Contains(mail[0].Text, "王小明") {
			t.Errorf("確認信不正確：%+v", mail)
		}
	})

	t.Run("重疊的時段坐不下，前後不重疊的可以", func(t *testing.T) {
		for _, c := range []struct {
			hour, minute int
			want         bool
		}{{16, 30, true}, {17, 0, false}, {19, 0, false}, {19, 30, true}} {
			if got := f.available(t, tomorrow(t, c.hour, c.minute), "3"); got != c.want {
				t.Errorf("%02d:%02d：預期 %v", c.hour, c.minute, c.want)
			}
		}
		if !f.available(t, at, "2") {
			t.Error("A1 還空著，兩個人應該訂得到")
		}
		apitest.WantError(t, f.API, http.StatusConflict, "slot_full", guest(at, 3))
	})

	t.Run("人多時併桌", func(t *testing.T) {
		noon := tomorrow(t, 12, 0)
		f.book(t, noon, 6)
		if list := f.list(t, noon); !slices.Equal(list[0].Tables, []string{"A1", "A2"}) {
			t.Errorf("桌位不正確：%+v", list[0].Tables)
		}
	})

	t.Run("不是時段的時間不能訂", func(t *testing.T) {
		for _, bad := range []time.Time{at.Add(time.Minute), tomorrow(t, 20, 0), tomorrow(t, 3, 0), at.AddDate(0, 0, -2), at.AddDate(0, 0, 40)} {
			apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "slot_unavailable", guest(bad, 2))
		}
	})

	t.Run("用連結查看並取消，桌位釋出", func(t *testing.T) {
		r := apitest.Want[apigen.GuestReservation](t, f.API, http.StatusOK, withToken("lookup", tok))
		if !r.Cancellable || r.PartySize != 3 || r.LocationName != "總店" {
			t.Errorf("內容不正確：%+v", r)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, withToken("cancel", tok))
		apitest.WantError(t, f.API, http.StatusConflict, "reservation_closed", withToken("cancel", tok))
		if !f.available(t, at, "3") {
			t.Error("取消之後桌位應該釋出")
		}
	})

	t.Run("錯誤的連結", func(t *testing.T) {
		for _, bad := range []string{"nope", tok[:len(tok)-2] + "AA"} {
			apitest.WantError(t, f.API, http.StatusNotFound, "not_found", withToken("lookup", bad))
		}
	})
}

func TestGuestBookingLimits(t *testing.T) {
	f := setup(t)
	noon := tomorrow(t, 12, 0)
	day := 0
	from := func(ip, email string) apitest.Request { // 每次訂不同天，不會因為客滿被拒絕
		day++
		r := guest(noon.AddDate(0, 0, day), 2)
		body := r.Body.(apigen.GuestReservationInput)
		body.Email = email
		r.Body, r.ClientIP = body, ip
		return r
	}

	t.Run("同一個 email 最多三筆還沒到的，取消後可以再訂，但不能無限次", func(t *testing.T) {
		var tokens []string
		book := func() {
			t.Helper()
			r := from("203.0.113.1", "a@example.com")
			tokens = append(tokens, apitest.Want[apigen.ReservationToken](t, f.API, http.StatusCreated, r).Token)
		}
		book()
		book()
		book()
		apitest.WantError(t, f.API, http.StatusTooManyRequests, "too_many_requests", from("203.0.113.1", "A@Example.com"))
		for i := range 3 {
			apitest.Want[any](t, f.API, http.StatusNoContent, withToken("cancel", tokens[i]))
			book()
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, withToken("cancel", tokens[3]))
		apitest.WantError(t, f.API, http.StatusTooManyRequests, "too_many_requests", from("203.0.113.1", "a@example.com"))
		if n := len(f.Mail.Take()); n != 6 {
			t.Errorf("被拒絕的不能寄信：預期 6 封，實際 %d", n)
		}
	})

	t.Run("換 email 也不能超過每個 IP 的次數，別的 IP 不受影響", func(t *testing.T) {
		email := func(i int) string { return strconv.Itoa(i) + "@example.com" }
		for i := range 10 {
			apitest.Want[any](t, f.API, http.StatusCreated, from("203.0.113.2", email(i)))
		}
		apitest.WantError(t, f.API, http.StatusTooManyRequests, "too_many_requests", from("203.0.113.2", email(10)))
		apitest.Want[any](t, f.API, http.StatusCreated, from("203.0.113.3", email(11)))
	})
}

func TestBookingGivesUpWaiting(t *testing.T) {
	f := setup(t)
	tx, err := f.DB.Admin.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), "SELECT id FROM locations FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	// 門市一直被鎖住時要放棄並歸還連線，不能無限等待，否則其他品牌也會跟著卡住。
	apitest.WantError(t, f.API, http.StatusServiceUnavailable, "busy", guest(tomorrow(t, 18, 0), 2))
}

func TestLastTableGoesToOneGuest(t *testing.T) {
	f := setup(t)
	at := tomorrow(t, 18, 0)

	// 自己扮演另一位顧客：握著門市的鎖佔用 A2，還沒 commit 時第二位顧客送出訂位。
	tx, err := f.DB.Admin.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), "SELECT id FROM locations FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), `
		WITH r AS (INSERT INTO reservations (brand_id, location_id, token_hash, starts_at, ends_at, party_size, guest_name, guest_phone)
		           SELECT brand_id, location_id, 'x', $1::timestamptz, $1::timestamptz + interval '90 minutes', 4, 'x', 'x'
		           FROM dining_tables WHERE name = 'A2' RETURNING *)
		INSERT INTO table_holds (brand_id, location_id, table_id, reservation_id, period)
		SELECT r.brand_id, r.location_id, t.id, r.id, tstzrange(r.starts_at, r.ends_at)
		FROM r JOIN dining_tables t ON t.location_id = r.location_id AND t.name = 'A2'`, at); err != nil {
		t.Fatal(err)
	}

	done := make(chan int, 1)
	go func() { done <- f.Do(t, guest(at, 3)).Code }()
	f.WaitUntilBlocked(t, done)
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if code := <-done; code != http.StatusConflict {
		t.Errorf("最後一張桌子已經被訂走：預期 409，收到 %d", code)
	}
}

func TestStaffManagesReservations(t *testing.T) {
	f := setup(t)
	at := tomorrow(t, 18, 0)

	staff := func(as string, party int) apitest.Request {
		return apitest.Request{Method: "POST", Path: main + "/reservations", As: as, Body: apigen.NewStaffReservation{
			RequestId: uuid.New(), StartsAt: at, PartySize: party, Name: "林先生", Phone: "0987654321",
		}}
	}
	act := func(id uuid.UUID, action string) apitest.Request {
		return apitest.Request{Method: "POST", Path: main + "/reservations/" + id.String() + "/" + action, As: amy}
	}

	apitest.Want[any](t, f.API, http.StatusCreated, staff(amy, 2))
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", staff(ben, 2))
	if mail := f.Mail.Take(); len(mail) != 0 {
		t.Errorf("沒有 email 就不寄信：%+v", mail)
	}

	t.Run("開始之前不能標記未到，開始之後可以", func(t *testing.T) {
		id := f.list(t, at)[0].Id
		apitest.WantError(t, f.API, http.StatusConflict, "reservation_not_started", act(id, "no-show"))
		if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE reservations SET starts_at = now() - interval '1 minute' WHERE id = $1", id); err != nil {
			t.Fatal(err)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, act(id, "no-show"))
		apitest.WantError(t, f.API, http.StatusConflict, "reservation_closed", act(id, "cancel"))
		if !f.available(t, at, "6") {
			t.Error("未到之後桌位應該釋出")
		}
	})

	t.Run("門市取消時通知顧客", func(t *testing.T) {
		f.book(t, at, 2)
		f.Mail.Take()
		apitest.Want[any](t, f.API, http.StatusNoContent, act(f.list(t, at)[0].Id, "cancel"))
		if mail := f.Mail.Take(); len(mail) != 1 || !strings.Contains(mail[0].Subject, "訂位已取消") {
			t.Errorf("取消通知不正確：%+v", mail)
		}
	})
}

func TestBookingSetup(t *testing.T) {
	f := setup(t)

	t.Run("營業時間不能顛倒或重疊", func(t *testing.T) {
		for _, bad := range [][]apigen.OpeningHours{
			{{Weekday: 1, OpensAt: "20:00", ClosesAt: "11:00"}},
			{{Weekday: 1, OpensAt: "16:00", ClosesAt: "20:00"}, {Weekday: 1, OpensAt: "11:00", ClosesAt: "17:00"}},
		} {
			apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "opening_hours_invalid", saveRules(bad))
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, saveRules([]apigen.OpeningHours{
			{Weekday: 1, OpensAt: "17:00", ClosesAt: "20:00"}, {Weekday: 1, OpensAt: "11:00", ClosesAt: "17:00"},
		}))
		rules := apitest.Want[apigen.BookingRules](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/booking-rules", As: amy})
		if len(rules.Hours) != 2 || rules.Hours[0].OpensAt != "11:00" || rules.TimeZone != "Asia/Taipei" {
			t.Errorf("營業規則不正確：%+v", rules)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, saveRules(everyDay("11:00", "21:00")))
	})
}

func TestOverdueTableIsNotBookable(t *testing.T) {
	f := setup(t)
	apitest.Want[any](t, f.API, http.StatusNoContent, saveRules(everyDay("00:00", "23:59")))
	party := 5 // 要併兩張桌子才坐得下，所以只要一張還有人就訂不到
	seat := apitest.Want[[]apigen.Table](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/tables", As: amy})[0].Id
	apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: main + "/visits", As: amy, Body: apigen.SeatInput{PartySize: 2, TableIds: []uuid.UUID{seat}},
	})
	// 三小時前入座，超過預計的 90 分鐘還沒離席。
	if _, err := f.DB.Admin.Exec(t.Context(),
		"UPDATE table_holds SET period = tstzrange(lower(period) - interval '3 hours', upper(period) - interval '3 hours')"); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	// 選一個現在剛好是早上 8 點多的時區，不管幾點執行測試，今天都還有時段。
	offset := 8 - now.UTC().Hour()
	if offset < -12 {
		offset += 24
	}
	// Etc/GMT 的正負號和一般寫法相反：Etc/GMT-8 是 UTC+8。
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE locations SET timezone = $1", fmt.Sprintf("Etc/GMT%+d", -offset)); err != nil {
		t.Fatal(err)
	}
	soon := now.Truncate(30 * time.Minute).Add(time.Hour) // 30–60 分鐘後的時段
	later := soon.Add(time.Hour)                          // 90 分鐘以後的時段
	book := func(at time.Time) apitest.Request {
		return apitest.Request{Method: "POST", Path: main + "/reservations", As: amy, Body: apigen.NewStaffReservation{
			RequestId: uuid.New(), StartsAt: at, PartySize: party, Name: "林先生", Phone: "0987654321",
		}}
	}
	apitest.WantError(t, f.API, http.StatusConflict, "slot_full", book(soon))
	id := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, book(later)).Id

	t.Run("座位圖上一直到現在都有人", func(t *testing.T) {
		day := apitest.Want[apigen.ReservationDay](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/reservations", As: amy})
		at := time.Now().Add(-10 * time.Minute) // 預計一個半小時前就該離席
		if !slices.ContainsFunc(day.Holds, func(h apigen.TableHold) bool {
			return h.TableId == seat && h.VisitId != nil && h.StartsAt.Before(at) && h.EndsAt.After(at)
		}) {
			t.Errorf("超時的來客不見了：%+v", day.Holds)
		}
	})

	t.Run("上一組還沒走時，修改下一組的資料可以留在原桌", func(t *testing.T) {
		if _, err := f.DB.Admin.Exec(t.Context(), `
			WITH h AS (UPDATE table_holds SET period = tstzrange($2, $2::timestamptz + interval '90 minutes') WHERE reservation_id = $1)
			UPDATE reservations SET starts_at = $2, ends_at = $2::timestamptz + interval '90 minutes' WHERE id = $1`, id, soon); err != nil {
			t.Fatal(err)
		}
		in := input(soon, party, seat, f.table(t, "A2"))
		in.Phone = "0911222333"
		apitest.Want[any](t, f.API, http.StatusNoContent, update(id, in))
		// 別人仍然不能訂這張桌子。
		apitest.WantError(t, f.API, http.StatusConflict, "table_unavailable", create(input(soon, 1, seat)))
	})
}

func TestAnonymize(t *testing.T) {
	f := setup(t)
	at := tomorrow(t, 18, 0)
	f.book(t, at, 2)
	f.book(t, at, 3)
	if _, err := f.DB.Admin.Exec(t.Context(),
		"UPDATE reservations SET starts_at = now() - interval '13 months', ends_at = now() - interval '12 months 1 day' WHERE party_size = 2"); err != nil {
		t.Fatal(err)
	}

	if _, err := f.DB.Admin.Exec(t.Context(), `
		INSERT INTO orders (brand_id, location_id, number, customer_name, request_id, created_at)
		SELECT l.brand_id, l.id, x.number, x.name, uuidv7(), now() - x.age
		FROM locations l JOIN brands b ON b.id = l.brand_id AND b.slug = 'sushi-go',
		     (VALUES (1, '陳小姐', interval '12 months 1 day'), (2, '林先生', interval '11 months')) x (number, name, age)`); err != nil {
		t.Fatal(err)
	}

	if _, err := f.DB.Admin.Exec(t.Context(), `
		INSERT INTO online_takeouts (brand_id, location_id, token_hash, name, phone, pickup_at, start_at, hold_until, request, quote, total, created_at)
		SELECT l.brand_id, l.id, x.phone::bytea, '陳小姐', x.phone, now(), now(), now(), '[]', '[]', 60, now() - x.age
		FROM locations l JOIN brands b ON b.id = l.brand_id AND b.slug = 'sushi-go',
		     (VALUES ('0911', interval '12 months 1 day'), ('0922', interval '11 months')) x (phone, age)`); err != nil {
		t.Fatal(err)
	}

	// 昨天打烊時忘了移除的，以及今天還在等的。
	if _, err := f.DB.Admin.Exec(t.Context(), `
		INSERT INTO waitlist_entries (brand_id, location_id, token_hash, number, party_size, guest_name, guest_phone, created_at)
		SELECT l.brand_id, l.id, x.name::bytea, 1, 2, x.name, '0911', now() - x.age
		FROM locations l JOIN brands b ON b.id = l.brand_id AND b.slug = 'sushi-go',
		     (VALUES ('yesterday', interval '13 hours'), ('today', interval '11 hours')) x (name, age)`); err != nil {
		t.Fatal(err)
	}

	for _, want := range []reservation.Anonymized{{Reservations: 1, Orders: 1, OnlineTakeouts: 1, Waitlist: 1}, {}} { // 第二次執行不會再處理同一筆
		n, err := reservation.Anonymize(t.Context(), f.DB.App, time.Now())
		if err != nil || n != want {
			t.Fatalf("預期處理 %+v，實際 %+v：%v", want, n, err)
		}
	}
	var takeout []string
	if err := f.DB.Admin.QueryRow(t.Context(), "SELECT array_agg(customer_name ORDER BY number) FROM orders").Scan(&takeout); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(takeout, []string{"", "林先生"}) {
		t.Errorf("只清除滿 12 個月的外帶稱呼：%q", takeout)
	}
	var online []string
	if err := f.DB.Admin.QueryRow(t.Context(), "SELECT array_agg(name || phone ORDER BY created_at) FROM online_takeouts").Scan(&online); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(online, []string{"", "陳小姐0922"}) {
		t.Errorf("只清除滿 12 個月的線上外帶：%q", online)
	}
	var waiting []string
	if err := f.DB.Admin.QueryRow(t.Context(), "SELECT array_agg(guest_name || guest_phone || (closed_at IS NULL) ORDER BY created_at) FROM waitlist_entries").Scan(&waiting); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(waiting, []string{"false", "today0911true"}) {
		t.Errorf("只結束超過 12 小時的候位：%q", waiting)
	}
	var name, phone string
	var email *string
	if err := f.DB.Admin.QueryRow(t.Context(), "SELECT guest_name, guest_phone, guest_email FROM reservations WHERE party_size = 2").Scan(&name, &phone, &email); err != nil {
		t.Fatal(err)
	}
	if name != "" || phone != "" || email != nil {
		t.Errorf("個資應該清空：%q %q %v", name, phone, email)
	}
	if list := f.list(t, at); len(list) != 1 || list[0].Name != "王小明" {
		t.Errorf("還沒滿 12 個月的不能動：%+v", list)
	}
	// 就算程式算錯時間，資料庫的函式也會拒絕。
	if _, err := reservation.Anonymize(t.Context(), f.DB.App, time.Now().AddDate(1, 0, 0)); err == nil {
		t.Error("應該拒絕清除未滿 30 天的資料")
	}
}
