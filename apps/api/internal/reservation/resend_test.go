package reservation_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 送出後沒有收到回應，再送一次。情境見 https://github.com/Alanwei0502/takotable/issues/98。

// changed 是同一次送出，但改了內容。用另一個 IP，才不會碰到每個 IP 的次數限制。
func changed(r apitest.Request, change func(*apigen.GuestReservationInput)) apitest.Request {
	body := r.Body.(apigen.GuestReservationInput)
	change(&body)
	r.Body, r.ClientIP = body, "203.0.113.9"
	return r
}

func TestGuestResends(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	first := guest(at, 6) // 併 A1、A2，整間坐滿
	tok := apitest.Want[apigen.ReservationToken](t, f.API, http.StatusCreated, first).Token
	lookup := func(t *testing.T, token string) apigen.GuestReservation {
		t.Helper()
		return apitest.Want[apigen.GuestReservation](t, f.API, http.StatusOK, withToken("lookup", token))
	}

	t.Run("重送最後一張桌子的訂位，得到同一筆而不是客滿", func(t *testing.T) {
		if again := apitest.Want[apigen.ReservationToken](t, f.API, http.StatusCreated, first).Token; again != tok {
			t.Errorf("連結應該相同：%s、%s", tok, again)
		}
		if n := len(f.list(t, at)); n != 1 {
			t.Errorf("應該只有一筆訂位，實際 %d", n)
		}
		if n := len(f.Mail.Take()); n != 1 {
			t.Errorf("應該只寄一封確認信，實際 %d", n)
		}
	})

	t.Run("重送前改了內容，不會多一筆，也不會改掉原本的", func(t *testing.T) {
		for name, change := range map[string]func(*apigen.GuestReservationInput){
			"時間":    func(b *apigen.GuestReservationInput) { b.StartsAt = tomorrow(t, 12, 0) },
			"人數":    func(b *apigen.GuestReservationInput) { b.PartySize = 5 },
			"姓名":    func(b *apigen.GuestReservationInput) { b.Name = "王大明" },
			"電話":    func(b *apigen.GuestReservationInput) { b.Phone = "0987654321" },
			"email": func(b *apigen.GuestReservationInput) { b.Email = "other@example.com" },
			"備註":    func(b *apigen.GuestReservationInput) { b.Note = "靠窗" },
		} {
			t.Run(name, func(t *testing.T) {
				apitest.WantError(t, f.API, http.StatusConflict, "already_booked", changed(first, change))
			})
		}
		if r := lookup(t, tok); !r.StartsAt.Equal(at) || r.PartySize != 6 || r.Name != "王小明" {
			t.Errorf("原本的訂位不能改變：%+v", r)
		}
		if n := len(f.list(t, at)); n != 1 {
			t.Errorf("應該只有一筆訂位，實際 %d", n)
		}
	})

	t.Run("別家門市用同一個識別碼，不會拿到這一筆", func(t *testing.T) {
		f.Subscribe(t, "sushi-go", amy)
		apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{
			Method: "POST", Path: "/brands/sushi-go/locations", As: amy, Body: apigen.Location{Slug: "taipei", Name: "台北店"},
		})
		r := first
		r.Path = "/shops/sushi-go/locations/taipei/reservations"
		apitest.WantError(t, f.API, http.StatusConflict, "already_booked", r)
	})

	t.Run("已經取消的不會復活，換一個識別碼就能再訂", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, withToken("cancel", tok))
		apitest.WantError(t, f.API, http.StatusConflict, "reservation_closed", first)
		if again := f.book(t, at, 6); again == tok {
			t.Error("新的訂位要有新的連結")
		}
	})
}

func TestGuestResendsAtTheLimit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var last apitest.Request
	for day := range 3 { // 同一個 email 最多三筆
		last = guest(tomorrow(t, 18, 0).AddDate(0, 0, day), 2)
		apitest.Want[any](t, f.API, http.StatusCreated, last)
	}
	apitest.WantError(t, f.API, http.StatusTooManyRequests, "too_many_requests", guest(tomorrow(t, 12, 0), 2))
	apitest.Want[apigen.ReservationToken](t, f.API, http.StatusCreated, last)
}

func TestSentTwiceTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	once := guest(at, 2)
	if codes := f.Together(t, "locations", once, once); !slices.Equal(codes, []int{http.StatusCreated, http.StatusCreated}) {
		t.Errorf("兩次都應該得到同一筆：%v", codes)
	}
	if n := len(f.list(t, at)); n != 1 {
		t.Errorf("應該只有一筆訂位，實際 %d", n)
	}
	if n := len(f.Mail.Take()); n != 1 {
		t.Errorf("應該只寄一封確認信，實際 %d", n)
	}
}

func TestStaffResends(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	a1, a2 := f.table(t, "A1"), f.table(t, "A2")
	email := "guest@example.com"
	in := input(at, 2, a1)
	in.Email = &email
	request := uuid.New()
	id := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, resend(request, in)).Id

	t.Run("重送得到同一筆，不會多佔一張桌子或多寄一封信", func(t *testing.T) {
		if again := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, resend(request, in)).Id; again != id {
			t.Errorf("應該是同一筆：%s、%s", id, again)
		}
		if list := f.list(t, at); len(list) != 1 || !slices.Equal(list[0].Tables, []string{"A1"}) {
			t.Errorf("應該只有一筆，坐在 A1：%+v", list)
		}
		if n := len(f.Mail.Take()); n != 1 {
			t.Errorf("應該只寄一封確認信，實際 %d", n)
		}
	})

	t.Run("改了桌子或拿掉 email 再送，說明原本的已經成立", func(t *testing.T) {
		other := in
		other.TableIds = &[]uuid.UUID{a2}
		apitest.WantError(t, f.API, http.StatusConflict, "already_booked", resend(request, other))
		other = in
		other.Email = nil
		apitest.WantError(t, f.API, http.StatusConflict, "already_booked", resend(request, other))
	})

	t.Run("沒有指定桌子的，由系統分配後重送也是同一筆", func(t *testing.T) {
		auto, request := input(at, 2), uuid.New()
		first := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, resend(request, auto)).Id
		if again := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, resend(request, auto)).Id; again != first {
			t.Errorf("應該是同一筆：%s、%s", first, again)
		}
	})
}
