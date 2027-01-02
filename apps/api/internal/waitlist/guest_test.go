package waitlist_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 情境見 https://github.com/Alanwei0502/takotable/issues/249。

const shop = "/shops/sushi-go/locations/main/waitlist"

func allowGuests(open bool) apitest.Request {
	return apitest.Request{Method: "PUT", Path: main + "/guest-waitlist", As: amy, Body: apigen.GuestWaitlistSetting{Open: open}}
}

// guest 是沒有登入的顧客送出的登記。
func guest(name, phone string, size int) apitest.Request {
	return apitest.Request{Method: "POST", Path: shop, Body: apigen.GuestWaitlistInput{RequestId: uuid.New(), Name: name, Phone: phone, PartySize: size}}
}

func withToken(action, tok string) apitest.Request {
	return apitest.Request{Method: "POST", Path: "/waitlist/" + action, Body: apigen.WaitlistToken{Token: tok}}
}

func setupGuest(t *testing.T) fixture {
	t.Helper()
	f := setup(t)
	apitest.Want[any](t, f.API, http.StatusNoContent, allowGuests(true))
	return f
}

func (f fixture) guest(t *testing.T, name, phone string, size int) string {
	t.Helper()
	return apitest.Want[apigen.WaitlistToken](t, f.API, http.StatusCreated, guest(name, phone, size)).Token
}

func (f fixture) wantProgress(t *testing.T, tok string, status apigen.WaitlistProgressStatus, ahead int) {
	t.Helper()
	p := apitest.Want[apigen.WaitlistProgress](t, f.API, http.StatusOK, withToken("lookup", tok))
	if p.Status != status || p.Ahead != ahead {
		t.Errorf("進度預期 %s、前面 %d 組，實際 %+v", status, ahead, p)
	}
}

func (f fixture) exec(t *testing.T, sql string) {
	t.Helper()
	if _, err := f.DB.Admin.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}

func TestGuestJoins(t *testing.T) {
	t.Parallel()
	f := setup(t)

	t.Run("預設沒有開放", func(t *testing.T) {
		if s := apitest.Want[apigen.ShopWaitlist](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: shop}); s.Open {
			t.Errorf("應該沒有開放：%+v", s)
		}
		apitest.WantError(t, f.API, http.StatusConflict, "waitlist_unavailable", guest("陳小姐", "0912-345-678", 2))
		f.wantNames(t)
	})

	t.Run("店員開放，按兩次只留一筆操作紀錄", func(t *testing.T) {
		for range 2 {
			apitest.Want[any](t, f.API, http.StatusNoContent, allowGuests(true))
		}
		var n int
		if err := f.DB.Admin.QueryRow(t.Context(), "SELECT count(*) FROM audit_logs WHERE action = 'guest_waitlist_set'").Scan(&n); err != nil || n != 1 {
			t.Errorf("操作紀錄預期 1 筆，實際 %d：%v", n, err)
		}
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", apitest.Request{Method: "PUT", Path: main + "/guest-waitlist", Body: apigen.GuestWaitlistSetting{Open: false}})
	})

	f.join(t, "先到的客人", 4)
	first := guest("陳小姐", "0912-345-678", 2)
	tok := apitest.Want[apigen.WaitlistToken](t, f.API, http.StatusCreated, first).Token

	t.Run("店員看得到，客人看到號碼與前面的組數", func(t *testing.T) {
		f.wantNames(t, "先到的客人", "陳小姐")
		p := apitest.Want[apigen.WaitlistProgress](t, f.API, http.StatusOK, withToken("lookup", tok))
		if p != (apigen.WaitlistProgress{BrandName: "sushi-go", LocationName: "總店", LocationSlug: "main", Number: 2, PartySize: 2, Status: apigen.WaitlistWaiting, Ahead: 1}) {
			t.Errorf("進度不正確：%+v", p)
		}
		s := apitest.Want[apigen.ShopWaitlist](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: shop})
		if !s.Open || s.Waiting != 2 {
			t.Errorf("登記頁應該開放，而且有 2 組在等：%+v", s)
		}
	})

	t.Run("沒有收到回應再送一次，是同一組", func(t *testing.T) {
		if again := apitest.Want[apigen.WaitlistToken](t, f.API, http.StatusCreated, first).Token; again != tok {
			t.Error("應該拿到同一個網址")
		}
		f.wantNames(t, "先到的客人", "陳小姐")
	})

	t.Run("同一支電話只能有一組，寫法不同也認得出來", func(t *testing.T) {
		for _, phone := range []string{"0912345678", "+886 912 345 678"} {
			apitest.WantError(t, f.API, http.StatusConflict, "already_waiting", guest("陳先生", phone, 2))
		}
		f.wantNames(t, "先到的客人", "陳小姐")
	})

	t.Run("電話只有符號時，不會當成和沒留電話的人同一支", func(t *testing.T) {
		f.guest(t, "黃小姐", "------", 2)
		f.guest(t, "張小姐", "++++++", 2)
		f.wantNames(t, "先到的客人", "陳小姐", "黃小姐", "張小姐")
	})

	t.Run("超過線上可以登記的人數", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", guest("林先生", "0922-000-000", 13))
	})

	t.Run("停止開放之後，已經在等的不受影響", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, allowGuests(false))
		apitest.WantError(t, f.API, http.StatusConflict, "waitlist_unavailable", guest("林先生", "0922-000-000", 2))
		f.wantProgress(t, tok, apigen.WaitlistWaiting, 1)
		if again := apitest.Want[apigen.WaitlistToken](t, f.API, http.StatusCreated, first).Token; again != tok {
			t.Error("停止之前登記成功的，重送仍然要拿到同一個網址")
		}
	})
}

func TestGuestProgress(t *testing.T) {
	t.Parallel()
	f := setupGuest(t)
	front := f.join(t, "先到的客人", 4)
	tok := f.guest(t, "陳小姐", "0912-345-678", 2)
	f.guest(t, "後到的客人", "0922-000-000", 2)
	mine := f.list(t, main)[1]

	f.wantProgress(t, tok, apigen.WaitlistWaiting, 1)
	apitest.Want[any](t, f.API, http.StatusCreated, seat(front.Id, 4, f.a1))
	f.wantProgress(t, tok, apigen.WaitlistWaiting, 0) // 後面的那一組不算
	apitest.Want[any](t, f.API, http.StatusNoContent, call(mine.Id))
	f.wantProgress(t, tok, apigen.WaitlistCalled, 0)
	apitest.Want[any](t, f.API, http.StatusCreated, seat(mine.Id, 2, f.a2))
	f.wantProgress(t, tok, apigen.WaitlistSeated, 0)
	apitest.WantError(t, f.API, http.StatusConflict, "waitlist_closed", withToken("cancel", tok))

	// 入座之後同一支電話可以再候位，例如吃完又帶另一批朋友來。
	f.guest(t, "陳小姐", "0912-345-678", 3)
}

func TestGuestCancels(t *testing.T) {
	t.Parallel()
	f := setupGuest(t)
	tok := f.guest(t, "陳小姐", "0912-345-678", 2)
	for range 2 { // 重複取消也成功
		apitest.Want[any](t, f.API, http.StatusNoContent, withToken("cancel", tok))
	}
	f.wantNames(t)
	f.wantProgress(t, tok, apigen.WaitlistClosed, 0)

	removed := f.guest(t, "陳小姐", "0912-345-678", 2) // 取消之後可以重新登記
	apitest.Want[any](t, f.API, http.StatusNoContent, remove(f.list(t, main)[0].Id))
	f.wantProgress(t, removed, apigen.WaitlistClosed, 0)
	apitest.Want[any](t, f.API, http.StatusNoContent, withToken("cancel", removed)) // 店員先移除了，結果一樣

	for _, action := range []string{"lookup", "cancel"} {
		for _, bad := range []string{"unknown", tok[:len(tok)-4] + "AAAA"} {
			apitest.WantError(t, f.API, http.StatusNotFound, "not_found", withToken(action, bad))
		}
	}
}

func TestGuestTogether(t *testing.T) {
	t.Parallel()
	f := setupGuest(t)

	t.Run("同一支電話同時登記兩次，只有一組", func(t *testing.T) {
		got := f.Together(t, "locations", guest("陳小姐", "0912-345-678", 2), guest("陳先生", "0912345678", 2))
		if slices.Sort(got); !slices.Equal(got, []int{201, 409}) {
			t.Errorf("預期只有一邊成功：%v", got)
		}
	})

	t.Run("客人取消時店員正好帶入座，只有一邊成功", func(t *testing.T) {
		tok := f.guest(t, "林先生", "0922-000-000", 2)
		e := f.list(t, main)[1]
		got := f.Together(t, "waitlist_entries", seat(e.Id, 2, f.a1), withToken("cancel", tok))
		if ok := slices.DeleteFunc(slices.Clone(got), func(c int) bool { return c == http.StatusConflict }); len(ok) != 1 {
			t.Errorf("預期一邊成功、一邊 409：%v", got)
		}
	})
}

func TestGuestCannotJoin(t *testing.T) {
	t.Parallel()

	t.Run("店裡離線時不收，已經登記的仍然看得到", func(t *testing.T) {
		f := setupGuest(t)
		tok := f.guest(t, "陳小姐", "0912-345-678", 2)
		device := apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, post(main+"/devices", apigen.DeviceInput{Name: "櫃台"})).Token
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: "/device/presence", Device: device, Body: apigen.ReportPresenceJSONBody{Watching: true}})
		f.exec(t, "UPDATE devices SET reported_at = now() - interval '2 minutes'")
		apitest.WantError(t, f.API, http.StatusConflict, "location_offline", guest("林先生", "0922-000-000", 2))
		f.wantProgress(t, tok, apigen.WaitlistWaiting, 0)
	})

	t.Run("超過 12 小時就結束", func(t *testing.T) {
		f := setupGuest(t)
		tok := f.guest(t, "陳小姐", "0912-345-678", 2)
		f.age(t, 13*time.Hour)
		f.wantProgress(t, tok, apigen.WaitlistClosed, 0)
		f.guest(t, "陳小姐", "0912-345-678", 2) // 隔天再來
	})

	t.Run("品牌停用時顧客頁暫停", func(t *testing.T) {
		f := setupGuest(t)
		f.exec(t, "UPDATE brands SET suspended_at = now() WHERE slug = 'sushi-go'")
		apitest.WantError(t, f.API, http.StatusForbidden, "brand_suspended", apitest.Request{Method: "GET", Path: shop})
		apitest.WantError(t, f.API, http.StatusForbidden, "brand_suspended", guest("林先生", "0922-000-000", 2))
	})

	t.Run("整間店共用一個 Wi-Fi，不會只收 10 組", func(t *testing.T) {
		f := setupGuest(t)
		from := func(i int) apitest.Request {
			r := guest("客人", fmt.Sprintf("0912-000-%03d", i), 2)
			r.ClientIP = "203.0.113.1"
			return r
		}
		for i := range 60 {
			apitest.Want[any](t, f.API, http.StatusCreated, from(i))
		}
		apitest.WantError(t, f.API, http.StatusTooManyRequests, "too_many_requests", from(60))
	})
}
