package reservation_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

func (f fixture) keepForWalkIns(t *testing.T, names ...string) {
	t.Helper()
	tables := f.day(t, time.Now()).Tables
	for i := range tables {
		tables[i].OnlineBookable = !slices.Contains(names, tables[i].Name)
	}
	plan := apitest.Want[apigen.FloorPlan](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/floor-plan", As: amy})
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: main + "/floor-plan", As: amy, Body: apigen.FloorPlanInput{
		Plan: plan, Tables: tables, RemovedTables: []uuid.UUID{},
	}})
}

func (f fixture) wantTables(t *testing.T, at time.Time, want ...[]string) {
	t.Helper()
	var got [][]string
	for _, r := range f.list(t, at) {
		got = append(got, r.Tables)
	}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("訂位的桌子應該是 %v，實際 %v", want, got)
	}
}

func guestAs(email string, at time.Time, party int) apitest.Request {
	return changed(guest(at, party), func(b *apigen.GuestReservationInput) { b.Email = email })
}

func TestOnlineTables(t *testing.T) {
	t.Parallel()
	evening := tomorrow(t, 18, 0)

	t.Run("新的桌子預設開放，改過之後會記住", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		f.keepForWalkIns(t, "A2")
		f.AddTable(t, main, amy, "A3", 2)
		tables := f.tables(t, amy, "sushi-go")
		if !tables["A1"].OnlineBookable || tables["A2"].OnlineBookable || !tables["A3"].OnlineBookable {
			t.Errorf("只有 A2 留給現場：%+v", tables)
		}
	})

	t.Run("顧客只訂得到開放的桌子，訂完就客滿", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		f.keepForWalkIns(t, "A2")
		f.book(t, evening, 2)
		if f.available(t, evening, "2") {
			t.Error("開放的桌子訂完，時段要顯示客滿")
		}
		apitest.WantError(t, f.API, http.StatusConflict, "slot_full", guestAs("other@example.com", evening, 2))
		f.wantTables(t, evening, []string{"A1"})
	})

	t.Run("店員代訂先用開放的桌子，不夠才用留給現場的", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		f.keepForWalkIns(t, "A1")
		f.create(t, input(evening, 2))
		f.wantTables(t, evening, []string{"A2"})
		f.create(t, input(evening, 2))
		f.wantTables(t, evening, []string{"A2"}, []string{"A1"})
	})

	t.Run("店員可以指定留給現場的桌子", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		f.keepForWalkIns(t, "A2")
		f.create(t, input(evening, 2, f.table(t, "A2")))
		f.wantTables(t, evening, []string{"A2"})
	})

	t.Run("併桌時只算開放的桌子，店員代訂可以併留給現場的", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		if !f.available(t, evening, "6") {
			t.Fatal("兩張都開放時併得起來")
		}
		f.keepForWalkIns(t, "A2")
		if f.available(t, evening, "6") {
			t.Error("線上坐不下 6 位")
		}
		apitest.WantError(t, f.API, http.StatusConflict, "slot_full", guest(evening, 6))
		f.create(t, input(evening, 6))
		f.wantTables(t, evening, []string{"A1", "A2"})
	})

	t.Run("桌子改成留給現場，原本的訂位不變，修改時也留在原桌", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		f.book(t, evening, 4)
		f.wantTables(t, evening, []string{"A2"})
		f.keepForWalkIns(t, "A2")
		f.wantTables(t, evening, []string{"A2"})

		id := f.list(t, evening)[0].Id
		in := input(evening, 4)
		in.Phone = "0922-222-222"
		apitest.Want[any](t, f.API, http.StatusNoContent, update(id, in))
		f.wantTables(t, evening, []string{"A2"})

		in.PartySize = 2
		in.TableIds = &[]uuid.UUID{f.table(t, "A2")}
		apitest.Want[any](t, f.API, http.StatusNoContent, update(id, in))
		f.wantTables(t, evening, []string{"A2"})
	})

	t.Run("沒有指定桌子的修改，不會因為原桌留給現場就多併一張", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		f.AddTable(t, main, amy, "A3", 2)
		id := f.create(t, input(evening, 4, f.table(t, "A2")))
		f.keepForWalkIns(t, "A2")
		apitest.Want[any](t, f.API, http.StatusNoContent, update(id, input(evening, 4)))
		f.wantTables(t, evening, []string{"A2"})
	})

	t.Run("訂到之後桌子改成留給現場，重送得到同一筆", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		r := guest(evening, 4)
		first := apitest.Want[apigen.ReservationToken](t, f.API, http.StatusCreated, r)
		f.keepForWalkIns(t, "A1", "A2")
		if again := apitest.Want[apigen.ReservationToken](t, f.API, http.StatusCreated, r); again != first {
			t.Error("重送要得到同一筆訂位")
		}
		f.wantTables(t, evening, []string{"A2"})
	})

	t.Run("全部留給現場時線上都客滿，店員仍然可以代訂", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		f.keepForWalkIns(t, "A1", "A2")
		if f.available(t, evening, "1") {
			t.Error("線上應該客滿")
		}
		apitest.WantError(t, f.API, http.StatusConflict, "slot_full", guest(evening, 1))
		f.create(t, input(evening, 2))
		f.wantTables(t, evening, []string{"A1"})
	})
}
