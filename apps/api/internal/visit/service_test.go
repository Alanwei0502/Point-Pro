package visit_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

// 帶位時會遇到的情境，見 docs/scenarios.md。

func party(size int, tables ...uuid.UUID) apitest.Request {
	return post(main+"/visits", apigen.SeatInput{PartySize: size, TableIds: tables})
}

func TestSeatingTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)

	t.Run("兩位店員同時把客人帶到同一張桌子，只有一組坐下", func(t *testing.T) {
		codes := f.Together(t, "locations", seat(nil, f.a1), seat(nil, f.a1))
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusCreated, http.StatusConflict}) {
			t.Errorf("狀態碼不正確：%v", codes)
		}
	})

	t.Run("併桌的其中一張同時被別人坐走，不會只佔到一半", func(t *testing.T) {
		codes := f.Together(t, "locations", seat(nil, f.a2, f.a3), seat(nil, f.a3, f.a2), seat(nil, f.a3))
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusCreated, http.StatusConflict, http.StatusConflict}) {
			t.Errorf("狀態碼不正確：%v", codes)
		}
		if n := len(f.floor(t).Visits); n != 2 {
			t.Errorf("失敗的不能留下來客：%d", n)
		}
	})

	t.Run("同一筆訂位同時按兩次入座，只成立一組來客", func(t *testing.T) {
		for _, v := range f.floor(t).Visits {
			apitest.Want[any](t, f.API, http.StatusNoContent, post(main+"/visits/"+v.Id.String()+"/end", nil))
		}
		id := f.reserve(t, f.a1, 10*time.Minute)
		codes := f.Together(t, "locations", seat(&id, f.a1), seat(&id, f.a2))
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusCreated, http.StatusConflict}) {
			t.Errorf("狀態碼不正確：%v", codes)
		}
	})
}

func TestPartySize(t *testing.T) {
	t.Parallel()
	f := setup(t)

	t.Run("加椅子：人數可以比座位多", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusCreated, party(5, f.a1))
		if v := f.floor(t).Visits; len(v) != 1 || v[0].PartySize != 5 {
			t.Errorf("人數不正確：%+v", v)
		}
	})

	t.Run("沒有人、太多人、沒選桌子或重複選同一張都不行", func(t *testing.T) {
		for name, r := range map[string]apitest.Request{
			"0 位": party(0, f.a2), "51 位": party(51, f.a2), "沒選桌子": party(2), "重複的桌子": party(2, f.a2, f.a2),
		} {
			if rec := f.Do(t, r); rec.Code != http.StatusBadRequest {
				t.Errorf("%s：預期 400，收到 %d", name, rec.Code)
			}
		}
	})

	t.Run("不能把客人帶到別家門市的桌子", func(t *testing.T) {
		elsewhere := f.AddTable(t, other, amy, "B1", 4)
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", party(2, elsewhere))
	})
}

func TestReservationArrives(t *testing.T) {
	t.Parallel()
	f := setup(t)
	act := func(id uuid.UUID, action string) apitest.Request {
		return post(main+"/reservations/"+id.String()+"/"+action, nil)
	}

	t.Run("提早到，而且實際人數不同", func(t *testing.T) {
		id := f.reserve(t, f.a1, 40*time.Minute)
		in := apigen.SeatInput{PartySize: 4, ReservationId: &id, TableIds: []uuid.UUID{f.a1}}
		visit := main + "/visits/" + apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post(main+"/visits", in)).Id.String()
		v := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: visit, As: amy})
		if v.PartySize != 4 || v.GuestName != "王小明" {
			t.Errorf("來客不正確：%+v", v)
		}
		// 自己的訂位已經入座，不會再擋住自己的桌子。
		for _, table := range f.floor(t).Tables {
			if table.Id == f.a1 && (table.VisitId == nil || table.NextReservationAt != nil) {
				t.Errorf("A1 應該是使用中，沒有接下來的訂位：%+v", table)
			}
		}
	})

	t.Run("上一組還沒走：換一張桌子坐，上一組不受影響", func(t *testing.T) {
		previous := f.seat(t, nil, f.a2)
		if _, err := f.DB.Admin.Exec(t.Context(), `UPDATE table_holds SET period = tstzrange(now() - interval '2 hours', now() - interval '30 minutes')
			WHERE table_id = $1`, f.a2); err != nil {
			t.Fatal(err)
		}
		id := f.reserve(t, f.a2, -time.Minute)
		apitest.WantError(t, f.API, http.StatusConflict, "table_occupied", seat(&id, f.a2))
		next := f.seat(t, &id, f.a3)
		for _, visit := range []string{previous, next} {
			apitest.Want[any](t, f.API, http.StatusNoContent, post(visit+"/end", nil))
		}
	})

	t.Run("客人沒來，標記未到之後桌子可以給現場客", func(t *testing.T) {
		id := f.reserve(t, f.a2, -20*time.Minute)
		apitest.WantError(t, f.API, http.StatusConflict, "table_reserved", seat(nil, f.a2))
		apitest.Want[any](t, f.API, http.StatusNoContent, act(id, "no-show"))
		f.seat(t, nil, f.a2)
		apitest.WantError(t, f.API, http.StatusConflict, "reservation_closed", seat(&id, f.a3)) // 標記之後才出現，要當成現場客
	})

	t.Run("取消的訂位不能入座，已入座的不能再取消或標記未到", func(t *testing.T) {
		a4 := f.AddTable(t, main, amy, "A4", 4)
		id := f.reserve(t, a4, -time.Minute)
		apitest.Want[any](t, f.API, http.StatusNoContent, act(id, "cancel"))
		apitest.WantError(t, f.API, http.StatusConflict, "reservation_closed", seat(&id, a4))
		id = f.reserve(t, a4, -time.Minute)
		f.seat(t, &id, a4)
		for _, action := range []string{"cancel", "no-show"} {
			apitest.WantError(t, f.API, http.StatusConflict, "reservation_closed", act(id, action))
		}
	})

	t.Run("別家門市的訂位不能在這裡入座", func(t *testing.T) {
		table := f.AddTable(t, other, amy, "B1", 4)
		id := f.reserve(t, f.a1, 24*time.Hour)
		r := post(strings.Replace(main, "/main", "/taipei", 1)+"/visits", apigen.SeatInput{PartySize: 2, ReservationId: &id, TableIds: []uuid.UUID{table}})
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", r)
	})
}
