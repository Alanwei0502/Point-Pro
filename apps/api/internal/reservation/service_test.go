package reservation_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

// 接訂位時會遇到的情境，見 docs/scenarios.md。

func act(id uuid.UUID, action string) apitest.Request {
	return apitest.Request{Method: "POST", Path: main + "/reservations/" + id.String() + "/" + action, As: amy}
}

func TestBookingTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	requests := make([]apitest.Request, 4)
	for i := range requests {
		requests[i] = guest(at, 2)
		body := requests[i].Body.(apigen.GuestReservationInput)
		body.Email = numberedEmail(i)
		requests[i].Body = body
	}
	codes := f.Together(t, "locations", requests...)
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusCreated, http.StatusCreated, http.StatusConflict, http.StatusConflict}) {
		t.Errorf("兩張桌子只能給兩組人：%v", codes)
	}
	var tables []string
	for _, r := range f.list(t, at) {
		tables = append(tables, r.Tables...)
	}
	if slices.Sort(tables); !slices.Equal(tables, []string{"A1", "A2"}) {
		t.Errorf("每張桌子只能分配一次：%v", tables)
	}
}

func numberedEmail(i int) string { return string(rune('a'+i)) + "@example.com" }

func TestGuestInput(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	for name, change := range map[string]func(*apigen.GuestReservationInput){
		"0 位":       func(b *apigen.GuestReservationInput) { b.PartySize = 0 },
		"線上最多 12 位": func(b *apigen.GuestReservationInput) { b.PartySize = 13 },
		"只有空白的姓名":   func(b *apigen.GuestReservationInput) { b.Name = "  " },
		"電話不是號碼":    func(b *apigen.GuestReservationInput) { b.Phone = "打給我" },
		"沒有 email":  func(b *apigen.GuestReservationInput) { b.Email = "" },
	} {
		r := guest(at, 2)
		body := r.Body.(apigen.GuestReservationInput)
		change(&body)
		r.Body = body
		if rec := f.Do(t, r); rec.Code != http.StatusBadRequest {
			t.Errorf("%s：預期 400，收到 %d：%s", name, rec.Code, rec.Body)
		}
	}
	if list := f.list(t, at); len(list) != 0 {
		t.Errorf("不應該有訂位：%+v", list)
	}
}

func TestBookingWhenMailIsDown(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.Mail.Break()
	tok := f.book(t, tomorrow(t, 18, 0), 2)
	if r := apitest.Want[apigen.GuestReservation](t, f.API, http.StatusOK, withToken("lookup", tok)); r.Status != apigen.Confirmed {
		t.Errorf("寄信失敗不影響訂位：%+v", r)
	}
}

func TestGuestCancelsTooLate(t *testing.T) {
	t.Parallel()
	f := setup(t)
	tok := f.book(t, tomorrow(t, 18, 0), 2)
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE reservations SET starts_at = now() - interval '1 minute'"); err != nil {
		t.Fatal(err)
	}
	if r := apitest.Want[apigen.GuestReservation](t, f.API, http.StatusOK, withToken("lookup", tok)); r.Cancellable {
		t.Error("已經開始就不能自己取消")
	}
	apitest.WantError(t, f.API, http.StatusConflict, "reservation_closed", withToken("cancel", tok))
}

func TestOpeningHoursChange(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	tok := f.book(t, at, 2)
	id := f.list(t, at)[0].Id

	t.Run("中午和晚上之間休息", func(t *testing.T) {
		split := append(everyDay("11:00", "14:00"), everyDay("17:00", "21:00")...)
		apitest.Want[any](t, f.API, http.StatusNoContent, saveRules(split))
		for _, c := range []struct {
			hour, minute int
			ok           bool
		}{{12, 30, true}, {13, 0, false}, {15, 0, false}, {17, 0, true}, {19, 30, true}, {20, 0, false}} {
			day := tomorrow(t, c.hour, c.minute).AddDate(0, 0, 1)
			if c.ok {
				f.create(t, input(day, 1))
			} else {
				apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "slot_unavailable", create(input(day, 1)))
			}
		}
	})

	t.Run("臨時公休：不能再訂，原本的訂位還在，可以改到別天", func(t *testing.T) {
		closed := slices.DeleteFunc(everyDay("11:00", "21:00"), func(h apigen.OpeningHours) bool { return h.Weekday == int(at.Weekday()) })
		apitest.Want[any](t, f.API, http.StatusNoContent, saveRules(closed))
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "slot_unavailable", guest(at, 2))
		if list := f.list(t, at); len(list) != 1 || list[0].Status != apigen.Confirmed {
			t.Fatalf("原本的訂位要由門市聯絡，不會自動取消：%+v", list)
		}
		moved := at.AddDate(0, 0, 1)
		in := input(moved, 2)
		email := "guest@example.com"
		in.Email = &email
		apitest.Want[any](t, f.API, http.StatusNoContent, update(id, in))
		if r := apitest.Want[apigen.GuestReservation](t, f.API, http.StatusOK, withToken("lookup", tok)); !r.StartsAt.Equal(moved) {
			t.Errorf("顧客的連結要看得到新的日期：%+v", r)
		}
	})

	t.Run("用餐時間改短之後，已經訂好的不變，新的照新規則", func(t *testing.T) {
		later := at.AddDate(0, 0, 3)
		f.create(t, input(later, 2))
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: main + "/booking-rules", As: amy, Body: apigen.BookingRulesInput{
			SlotMinutes: 30, DiningMinutes: 60, BookingDays: 30, Hours: everyDay("11:00", "21:00"),
		}})
		f.create(t, input(later, 4))
		var minutes []int
		for _, r := range f.list(t, later) {
			minutes = append(minutes, int(r.EndsAt.Sub(r.StartsAt)/time.Minute))
		}
		if !slices.Equal(minutes, []int{90, 60}) {
			t.Errorf("用餐時間不正確：%v", minutes)
		}
	})
}

func TestMoreTables(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	f.create(t, input(at, 6)) // 併 A1、A2，整間坐滿

	apitest.WantError(t, f.API, http.StatusConflict, "slot_full", guest(at, 2))
	f.AddTable(t, main, amy, "A3", 2)
	f.book(t, at, 2) // 加了桌子就能訂
	apitest.WantError(t, f.API, http.StatusConflict, "slot_full", create(input(at.AddDate(0, 0, 1), 20)))
}

func TestReservationWhileSuspended(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	tok := f.book(t, at, 2)
	suspend := func(suspended bool) {
		t.Helper()
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: "/platform/brands/sushi-go/suspension", As: "ops@example.com", PlatformAdmin: true, Body: apigen.SuspensionInput{Suspended: suspended},
		})
	}
	suspend(true)
	apitest.WantError(t, f.API, http.StatusForbidden, "brand_suspended", guest(at, 2))
	apitest.WantError(t, f.API, http.StatusForbidden, "brand_suspended", create(input(at, 2)))
	apitest.Want[any](t, f.API, http.StatusOK, withToken("lookup", tok)) // 已經訂位的人仍然看得到
	apitest.WantError(t, f.API, http.StatusForbidden, "brand_suspended", withToken("cancel", tok))
	suspend(false)
	apitest.Want[any](t, f.API, http.StatusNoContent, withToken("cancel", tok))
}

func TestCancelTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	tok := f.book(t, at, 2)
	f.Mail.Take()
	codes := f.Together(t, "reservations", withToken("cancel", tok), act(f.list(t, at)[0].Id, "cancel"))
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusNoContent, http.StatusConflict}) {
		t.Errorf("顧客和門市同時取消，只算一次：%v", codes)
	}
}
