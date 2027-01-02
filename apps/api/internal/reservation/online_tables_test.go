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

func keepForWalkIns(t *testing.T, f fixture, kept ...string) {
	t.Helper()
	tables := []apigen.Table{}
	for _, x := range f.tables(t, amy, "sushi-go") {
		x.OnlineBookable = !slices.Contains(kept, x.Name)
		tables = append(tables, x)
	}
	apitest.Want[any](t, f.API, http.StatusNoContent, savePlan(amy, "sushi-go", nil, nil, tables...))
}

func (f fixture) tablesOf(t *testing.T, at time.Time, id uuid.UUID) []string {
	t.Helper()
	for _, r := range f.list(t, at) {
		if r.Id == id {
			return r.Tables
		}
	}
	t.Fatalf("找不到訂位 %s", id)
	return nil
}

func TestTablesKeptForWalkIns(t *testing.T) {
	t.Parallel()
	f := setup(t)
	keepForWalkIns(t, f, "A2")
	at := tomorrow(t, 18, 0)

	t.Run("座位圖記得哪些桌子留給現場", func(t *testing.T) {
		tables := f.tables(t, amy, "sushi-go")
		if !tables["A1"].OnlineBookable || tables["A2"].OnlineBookable {
			t.Errorf("A1 開放、A2 留給現場，實際 %+v", tables)
		}
	})

	t.Run("顧客只訂得到開放的桌子，訂完就客滿", func(t *testing.T) {
		if f.available(t, at, "3") {
			t.Error("開放的 A1 坐不下 3 位，應該客滿")
		}
		f.book(t, at, 2)
		if list := f.list(t, at); len(list) != 1 || !slices.Equal(list[0].Tables, []string{"A1"}) {
			t.Errorf("應該分配 A1：%+v", list)
		}
		if f.available(t, at, "2") {
			t.Error("時段應該顯示客滿")
		}
		apitest.WantError(t, f.API, http.StatusConflict, "slot_full", guest(at, 2))
	})

	t.Run("店員代訂先用開放的桌子，坐不下才用留給現場的", func(t *testing.T) {
		next := at.AddDate(0, 0, 1)
		for _, want := range []string{"A1", "A2"} {
			if got := f.tablesOf(t, next, f.create(t, input(next, 2))); !slices.Equal(got, []string{want}) {
				t.Errorf("應該分配 %s，實際 %v", want, got)
			}
		}
	})

	t.Run("店員可以指定留給現場的桌子", func(t *testing.T) {
		day := at.AddDate(0, 0, 2)
		if got := f.tablesOf(t, day, f.create(t, input(day, 2, f.table(t, "A2")))); !slices.Equal(got, []string{"A2"}) {
			t.Errorf("應該得到 A2，實際 %v", got)
		}
	})
}

func TestStaffPrefersLargerOpenTable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	keepForWalkIns(t, f, "A1")
	at := tomorrow(t, 18, 0)
	if got := f.tablesOf(t, at, f.create(t, input(at, 2))); !slices.Equal(got, []string{"A2"}) {
		t.Errorf("A1 比較小但留給現場，應該先用開放的 A2，實際 %v", got)
	}
}

func TestCombiningWithKeptTable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	if !f.available(t, at, "6") {
		t.Fatal("兩張都開放時，併桌坐得下 6 位")
	}
	keepForWalkIns(t, f, "A2")
	if f.available(t, at, "6") {
		t.Error("少了 A2 就坐不下，線上應該客滿")
	}
	apitest.WantError(t, f.API, http.StatusConflict, "slot_full", guest(at, 6))
	if got := f.tablesOf(t, at, f.create(t, input(at, 6))); !slices.Equal(got, []string{"A1", "A2"}) {
		t.Errorf("店員代訂應該併桌，實際 %v", got)
	}
}

func TestKeepingTableWithReservation(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	f.book(t, at, 2)
	keepForWalkIns(t, f, "A1")
	booked := f.list(t, at)
	if len(booked) != 1 || booked[0].Status != apigen.Confirmed || !slices.Equal(booked[0].Tables, []string{"A1"}) {
		t.Fatalf("原本的訂位要保留在 A1：%+v", booked)
	}
	for name, chosen := range map[string][]uuid.UUID{"畫面帶著原本的桌子": {f.table(t, "A1")}, "沒有指定桌子": nil} {
		t.Run(name, func(t *testing.T) {
			in := input(at, 2, chosen...)
			in.Phone = "0900000000"
			apitest.Want[any](t, f.API, http.StatusNoContent, update(booked[0].Id, in))
			if got := f.tablesOf(t, at, booked[0].Id); !slices.Equal(got, []string{"A1"}) {
				t.Errorf("只改電話要留在 A1，實際 %v", got)
			}
		})
	}
}

func TestResendAfterTableIsKept(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	first := guest(at, 2)
	token := apitest.Want[apigen.ReservationToken](t, f.API, http.StatusCreated, first).Token
	keepForWalkIns(t, f, "A1", "A2")
	if again := apitest.Want[apigen.ReservationToken](t, f.API, http.StatusCreated, first).Token; again != token {
		t.Errorf("重送應該得到同一筆：%s、%s", token, again)
	}
	if n := len(f.list(t, at)); n != 1 {
		t.Errorf("應該只有一筆訂位，實際 %d", n)
	}
}

func TestEveryTableKeptForWalkIns(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	if !f.available(t, at, "1") {
		t.Fatal("顧客打開訂位頁時還有空桌")
	}
	keepForWalkIns(t, f, "A1", "A2")
	if f.available(t, at, "1") {
		t.Error("全部留給現場，線上應該客滿")
	}
	apitest.WantError(t, f.API, http.StatusConflict, "slot_full", guest(at, 1))
	f.create(t, input(at, 2))
	apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: main + "/visits", As: amy, Body: apigen.SeatInput{PartySize: 2, TableIds: []uuid.UUID{f.table(t, "A2")}},
	})
}
