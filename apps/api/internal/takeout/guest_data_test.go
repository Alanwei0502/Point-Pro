package takeout_test

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 情境見 https://github.com/Alanwei0502/takotable/issues/244。程式在 internal/reservation；
// 測試放在這裡，因為準備已經付清的線上外帶要用這個 package 的工具。

const (
	chen = "0912-345-678" // f.order 的顧客
	wang = "0922-111-222"
)

func searchGuest(phone string) apitest.Request {
	return manage("POST", "/brands/sushi-go/guest-data/search", apigen.GuestPhone{Phone: phone})
}

func eraseGuest(phone string) apitest.Request {
	return manage("POST", "/brands/sushi-go/guest-data/erase", apigen.GuestPhone{Phone: phone})
}

func (f openShop) guestData(t *testing.T, phone string) []apigen.GuestRecord {
	t.Helper()
	return apitest.Want[[]apigen.GuestRecord](t, f.API, http.StatusOK, searchGuest(phone))
}

func (f openShop) erased(t *testing.T, phone string, reservations, takeouts int) {
	t.Helper()
	got := apitest.Want[apigen.GuestErasure](t, f.API, http.StatusOK, eraseGuest(phone))
	if want := (apigen.GuestErasure{Reservations: reservations, Takeouts: takeouts}); got != want {
		t.Errorf("預期刪除 %+v，實際 %+v", want, got)
	}
}

// refused 確認不能刪除，而且一筆都沒有動到。
func (f openShop) refused(t *testing.T, phone string) {
	t.Helper()
	before := f.guestData(t, phone)
	if !slices.ContainsFunc(before, func(r apigen.GuestRecord) bool { return r.Active }) {
		t.Errorf("搜尋結果要標示還在進行的那一筆：%+v", before)
	}
	apitest.WantError(t, f.API, http.StatusConflict, "guest_active", eraseGuest(phone))
	if after := f.guestData(t, phone); len(after) != len(before) {
		t.Errorf("拒絕時不能刪掉其中幾筆：原本 %d 筆，剩下 %d 筆", len(before), len(after))
	}
}

// reserve 是店員代訂的明天第一個時段。
func (f openShop) reserve(t *testing.T, location, phone string, party int) uuid.UUID {
	t.Helper()
	day := f.day(t, location, f.tomorrow(t, location))
	email := "guest@example.com"
	return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, manage("POST", location+"/reservations", apigen.NewStaffReservation{
		RequestId: uuid.New(), StartsAt: day.Slots[0], PartySize: party, Name: "陳小姐", Phone: phone, Email: &email, Note: "對花生過敏",
	})).Id
}

// tomorrow 以門市當地的日期為準。
func (f openShop) tomorrow(t *testing.T, location string) time.Time {
	t.Helper()
	day := f.day(t, location, time.Now())
	zone, err := time.LoadLocation(day.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	return day.Now.In(zone).AddDate(0, 0, 1)
}

func (f openShop) day(t *testing.T, location string, date time.Time) apigen.ReservationDay {
	t.Helper()
	return apitest.Want[apigen.ReservationDay](t, f.API, http.StatusOK, manage("GET", location+"/reservations?date="+date.Format(time.DateOnly), nil))
}

func (f openShop) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.DB.Admin.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// past 讓目前所有的訂位都結束。
func (f openShop) past(t *testing.T) {
	t.Helper()
	f.exec(t, "DELETE FROM table_holds WHERE reservation_id IS NOT NULL")
	f.exec(t, "UPDATE reservations SET starts_at = now() - interval '3 days', ends_at = now() - interval '3 days' + interval '90 minutes'")
}

// collected 是做好也取走的線上外帶。
func (f openShop) collected(t *testing.T) uuid.UUID {
	t.Helper()
	f.paid(t, f.pickups(t)[0].At)
	o := f.orders(t)[0]
	f.serve(t, o.Items[0], 2)
	apitest.Want[any](t, f.API, http.StatusNoContent, pickUp(o.Id))
	return o.Id
}

func (f openShop) erasures(t *testing.T) []apigen.AuditLog {
	t.Helper()
	logs := apitest.Want[[]apigen.AuditLog](t, f.API, http.StatusOK, manage("GET", "/brands/sushi-go/audit-logs", nil))
	return slices.DeleteFunc(logs, func(l apigen.AuditLog) bool { return l.Action != "guest_data_erased" })
}

func TestEraseGuestData(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	f.AddTable(t, main, amy, "A1", 4)

	// 第二家門市：要求刪除的人不會說是哪一家。
	const branch = "/brands/sushi-go/locations/branch"
	f.Subscribe(t, "sushi-go", amy)
	apitest.Want[any](t, f.API, http.StatusCreated, manage("POST", "/brands/sushi-go/locations", apigen.Location{Slug: "branch", Name: "分店"}))
	apitest.Want[any](t, f.API, http.StatusNoContent, manage("PUT", branch+"/booking-rules", apigen.BookingRulesInput{
		SlotMinutes: 30, DiningMinutes: 90, BookingDays: 30, Hours: weekly("11:00", "20:00"),
	}))
	f.AddTable(t, branch, amy, "B1", 4)

	f.reserve(t, main, "+886 912 345 678", 2)
	f.past(t)
	f.reserve(t, branch, chen, 3)
	f.past(t)
	f.exec(t, "UPDATE reservations SET status = 'seated'")
	visited := func(want int) uuid.UUID { // 再訂一次分店，店員看到先前來過幾次
		t.Helper()
		id := f.reserve(t, branch, chen, 2)
		tomorrow := f.tomorrow(t, branch)
		for _, r := range f.day(t, branch, tomorrow).Reservations {
			if r.Id == id && r.PastVisits != want {
				t.Errorf("先前來過的次數應該是 %d，實際 %d", want, r.PastVisits)
			}
		}
		return id
	}
	again := visited(1)
	apitest.Want[any](t, f.API, http.StatusNoContent, manage("POST", branch+"/reservations/"+again.String()+"/cancel", nil))
	f.reserve(t, main, wang, 4)
	order := f.collected(t)
	sales := f.bills(t)

	found := f.guestData(t, "0912345678")
	if len(found) != 4 {
		t.Fatalf("寫法不同、不同門市的都要找到，別人的不能出現：%+v", found)
	}
	places := map[string]int{}
	for i, r := range found {
		places[string(r.Kind)+" "+r.LocationName]++
		if r.Active || r.Name != "陳小姐" || r.Phone == "" {
			t.Errorf("結束的紀錄要有姓名與電話，而且可以刪除：%+v", r)
		}
		if i > 0 && r.At.After(found[i-1].At) {
			t.Error("新的要在前面")
		}
		if r.Kind == apigen.GuestRecordKindReservation && (r.Note != "對花生過敏" || r.Email == nil) {
			t.Errorf("顧客要看得到留下的所有資料：%+v", r)
		}
		if r.Kind == apigen.GuestRecordKindTakeout && r.OrderNumber == nil {
			t.Errorf("外帶要有單號：%+v", r)
		}
	}
	if fmt.Sprint(places) != "map[reservation 分店:2 reservation 總店:1 takeout 總店:1]" {
		t.Errorf("來源不正確：%v", places)
	}

	f.erased(t, chen, 3, 1)
	if left := f.guestData(t, chen); len(left) != 0 {
		t.Errorf("刪除之後不能再找到：%+v", left)
	}
	if other := f.guestData(t, wang); len(other) != 1 {
		t.Errorf("別人的資料不能動：%+v", other)
	}
	if got := f.bills(t); len(got.Bills) != 1 || got.Bills[0].Total != sales.Bills[0].Total {
		t.Errorf("帳單與營業額要留著：%+v", got)
	}

	// 資料庫裡任何一個欄位都不能留下來。
	var left int
	if err := f.DB.Admin.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM reservations WHERE guest_phone_key = '912345678' OR (anonymized_at IS NOT NULL AND (guest_name || note || COALESCE(guest_email, '')) <> ''))
		     + (SELECT count(*) FROM online_takeouts WHERE name || phone || cancel_reason <> '' OR request::text || quote::text LIKE '%芥末%')
		     + (SELECT count(*) FROM orders WHERE id = $1 AND customer_name <> '')
		     + (SELECT count(*) FROM order_items WHERE order_id = $1 AND note <> '')`, order).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("還有 %d 筆留著個資", left)
	}

	// 操作紀錄只有筆數，不然等於又存了一份。
	logs := f.erasures(t)
	if len(logs) != 1 || fmt.Sprint(logs[0].Detail) != "map[reservations:3 takeouts:1]" {
		t.Errorf("操作紀錄只寫刪除了幾筆：%+v", logs)
	}

	t.Run("重複刪除會成功，不會再留一筆紀錄", func(t *testing.T) {
		f.erased(t, chen, 0, 0)
		if n := len(f.erasures(t)); n != 1 {
			t.Errorf("沒有刪除任何資料時不用記錄：%d 筆", n)
		}
	})

	t.Run("同一支電話之後再訂位，來過的次數從 0 開始", func(t *testing.T) {
		visited(0)
		if got := f.guestData(t, chen); len(got) != 1 {
			t.Errorf("新的訂位是新的資料：%+v", got)
		}
	})
}

// cancelledFor 是一位顧客付清之後，被店家取消並退款的線上外帶。
func (f openShop) cancelledFor(t *testing.T, name, phone, reason string) {
	t.Helper()
	req := f.order(f.pickups(t)[1].At)
	input := req.Body.(apigen.OnlineTakeoutInput)
	input.Name, input.Phone = name, phone
	req.Body = input
	payment, _ := f.authorize(t, apitest.Want[apigen.TakeoutToken](t, f.API, http.StatusCreated, req).Token)
	f.confirm(t, payment, apigen.Paid)
	apitest.Want[any](t, f.API, http.StatusNoContent, cancel(f.orders(t)[0].Id, reason))
}

// wantReasons 核對操作紀錄裡每一張取消的外帶（依單號）留著什麼原因。
func (f openShop) wantReasons(t *testing.T, want map[string]string) {
	t.Helper()
	got := map[string]string{}
	for _, l := range apitest.Want[[]apigen.AuditLog](t, f.API, http.StatusOK, manage("GET", "/brands/sushi-go/audit-logs", nil)) {
		if l.Action == "takeout_cancelled" {
			if l.Detail["total"] != "120" || l.Actor == "" {
				t.Errorf("仍然要看得出誰取消的、退款多少：%+v", l)
			}
			got[l.Detail["order"]] = l.Detail["reason"]
		}
	}
	if !maps.Equal(got, want) {
		t.Errorf("操作紀錄裡的取消原因：預期 %v，實際 %v", want, got)
	}
}

// 情境見 https://github.com/Alanwei0502/takotable/issues/274。
func TestEraseCancelReasons(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	f.cancelledFor(t, "陳小姐", chen, "陳小姐來電取消")
	f.cancelledFor(t, "王先生", wang, "王先生改天再來")

	// 直接呼叫資料庫的函式，也清不掉還沒有刪除個資的，或是其他品牌的。
	erase := func(brand string) {
		t.Helper()
		err := pgx.BeginFunc(t.Context(), f.DB.App, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), "SELECT set_config('app.brand_id', $1, true), erase_cancel_reasons()", brand)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	both := map[string]string{"1": "陳小姐來電取消", "2": "王先生改天再來"}
	var brand string
	if err := f.DB.Admin.QueryRow(t.Context(), "SELECT id FROM brands WHERE slug = 'sushi-go'").Scan(&brand); err != nil {
		t.Fatal(err)
	}
	erase(brand)
	f.wantReasons(t, both)

	f.erased(t, chen, 0, 1)
	f.wantReasons(t, map[string]string{"1": "", "2": "王先生改天再來"})

	f.exec(t, "UPDATE online_takeouts SET phone = ''")
	erase(uuid.NewString())
	erase("")
	f.wantReasons(t, map[string]string{"1": "", "2": "王先生改天再來"})
}

func TestEraseGuestDataTogether(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	f.collected(t)
	codes := f.Together(t, "online_takeouts", eraseGuest(chen), eraseGuest(chen))
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusOK}) {
		t.Errorf("同時刪除都要成功：%v", codes)
	}
	if n := len(f.erasures(t)); n != 1 {
		t.Errorf("只有真的刪除的那一次要記錄：%d 筆", n)
	}
}

func TestGuestStillActive(t *testing.T) {
	t.Parallel()

	t.Run("訂位還沒結束；取消之後可以刪除", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		f.AddTable(t, main, amy, "A1", 4)
		f.reserve(t, main, chen, 2)
		f.past(t)
		id := f.reserve(t, main, chen, 2)
		f.refused(t, chen) // 先前結束的那一筆也不能先刪
		apitest.Want[any](t, f.API, http.StatusNoContent, manage("POST", main+"/reservations/"+id.String()+"/cancel", nil))
		f.erased(t, chen, 2, 0)
	})

	t.Run("用餐中；離席之後可以刪除", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		table := f.AddTable(t, main, amy, "A1", 4)
		id := f.reserve(t, main, chen, 2)
		visit := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, manage("POST", main+"/visits", apigen.SeatInput{
			PartySize: 2, ReservationId: &id, TableIds: []uuid.UUID{table},
		})).Id
		f.refused(t, chen)
		apitest.Want[any](t, f.API, http.StatusNoContent, manage("POST", main+"/visits/"+visit.String()+"/end", nil))
		f.erased(t, chen, 1, 0)
	})

	t.Run("線上外帶等待付款；保留過期之後可以刪除，也不會再成立", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		token := f.place(t, f.pickups(t)[0].At)
		payment, _ := f.authorize(t, token)
		f.refused(t, chen)
		f.expire(t)
		f.erased(t, chen, 0, 1)
		// 顧客還停在 LINE Pay 的頁面，這時候才按付款。
		f.Do(t, guest("/payments/confirm", apigen.PaymentToken{Token: payment}))
		f.notCharged(t)
	})

	t.Run("付清了還沒取餐；取餐之後可以刪除", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		f.paid(t, f.pickups(t)[0].At)
		f.refused(t, chen)
		o := f.orders(t)[0]
		f.serve(t, o.Items[0], 2)
		f.refused(t, chen)
		apitest.Want[any](t, f.API, http.StatusNoContent, pickUp(o.Id))
		f.erased(t, chen, 0, 1)
	})

	t.Run("取消了但退款還沒完成；退款之後可以刪除", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		f.paid(t, f.pickups(t)[0].At)
		f.LinePay.DropRequests(1)
		apitest.Want[any](t, f.API, http.StatusNoContent, cancel(f.orders(t)[0].Id, "陳小姐來電取消"))
		f.refused(t, chen)
		f.settle(t)
		f.erased(t, chen, 0, 1)
	})
}

func TestGuestDataAccess(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	f.collected(t)
	each := func(phone string) []apitest.Request { return []apitest.Request{searchGuest(phone), eraseGuest(phone)} }

	const kim = "kim@example.com"
	invitation := apitest.Want[apigen.InvitationToken](t, f.API, http.StatusCreated, manage("POST", "/brands/sushi-go/invitations", map[string]any{
		"role": "manager", "displayName": "Kim", "locations": []string{"main"},
	})).Token
	apitest.Want[any](t, f.API, http.StatusOK, apitest.Request{Method: "POST", Path: "/invitations/accept", As: kim, Body: apigen.InvitationTokenInput{Token: invitation}})
	for _, r := range each(chen) {
		r.As = kim
		apitest.WantError(t, f.API, http.StatusForbidden, "forbidden", r)
		r.As = ben
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", r)
		r.As = ""
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", r)
	}
	for _, r := range each("+() - ()") { // 沒有數字的電話會和所有清除過的資料相同
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "invalid_request", r)
	}

	// 別的品牌有同一支電話。
	apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands", As: ben, Body: apigen.NewBrand{
		Slug: "ben-shop", Name: "Ben", DisplayName: "Ben", Location: apigen.Location{Slug: "main", Name: "本店"},
	}})
	r := apitest.Request{Method: "POST", Path: "/brands/ben-shop/guest-data/erase", As: ben, Body: apigen.GuestPhone{Phone: chen}}
	if got := apitest.Want[apigen.GuestErasure](t, f.API, http.StatusOK, r); got.Takeouts != 0 {
		t.Errorf("不能刪到別的品牌的資料：%+v", got)
	}

	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
		Method: "PUT", Path: "/platform/brands/sushi-go/suspension", As: "ops@example.com", PlatformAdmin: true, Body: apigen.SuspensionInput{Suspended: true},
	})
	if got := f.guestData(t, chen); len(got) != 1 {
		t.Errorf("停用的品牌仍然可以查詢：%+v", got)
	}
	apitest.WantError(t, f.API, http.StatusForbidden, "brand_suspended", eraseGuest(chen))
}
