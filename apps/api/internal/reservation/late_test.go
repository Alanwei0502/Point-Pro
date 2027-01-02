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

// 遲到的客人換到剛空出來的桌子。情境見 https://github.com/Alanwei0502/takotable/issues/106。

// late 建立一筆 20 分鐘前開始的訂位，保留 A1；A2 的上一組客人在訂位開始之後、10 分鐘前離席。
func late(t *testing.T, f fixture) (id uuid.UUID, starts time.Time) {
	t.Helper()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.DB.Admin.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	id = f.create(t, input(tomorrow(t, 18, 0), 2, f.table(t, "A1")))
	exec("UPDATE reservations SET starts_at = now() - interval '20 minutes', ends_at = now() + interval '70 minutes' WHERE id = $1", id)
	exec("UPDATE table_holds h SET period = tstzrange(r.starts_at, r.ends_at) FROM reservations r WHERE r.id = h.reservation_id AND r.id = $1", id)
	visit := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: main + "/visits", As: amy, Body: apigen.SeatInput{PartySize: 4, TableIds: []uuid.UUID{f.table(t, "A2")}},
	}).Id
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "POST", Path: main + "/visits/" + visit.String() + "/end", As: amy})
	exec("UPDATE table_holds SET period = tstzrange(now() - interval '2 hours', now() - interval '10 minutes') WHERE visit_id = $1", visit)
	if err := f.DB.Admin.QueryRow(t.Context(), "SELECT starts_at FROM reservations WHERE id = $1", id).Scan(&starts); err != nil {
		t.Fatal(err)
	}
	return id, starts
}

// held 是訂位目前保留的桌子與時間。
func (f fixture) held(t *testing.T, id uuid.UUID) (holds []apigen.TableHold) {
	t.Helper()
	for _, h := range f.day(t, time.Now()).Holds {
		if h.ReservationId != nil && *h.ReservationId == id {
			holds = append(holds, h)
		}
	}
	return holds
}

func TestLateGuestMovesToFreedTable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, starts := late(t, f)
	a1, a2 := f.table(t, "A1"), f.table(t, "A2")

	before := f.held(t, id)
	phone := input(starts, 2, a1)
	phone.Phone = "0900000000"
	apitest.Want[any](t, f.API, http.StatusNoContent, update(id, phone))
	if after := f.held(t, id); len(after) != 1 || after[0].TableId != a1 || !after[0].StartsAt.Equal(before[0].StartsAt) {
		t.Errorf("只改電話時桌子與時間都不變：%+v", after)
	}

	apitest.Want[any](t, f.API, http.StatusNoContent, update(id, input(starts, 4, a2)))
	holds := f.held(t, id)
	if len(holds) != 1 || holds[0].TableId != a2 || time.Since(holds[0].StartsAt) > time.Minute || !holds[0].EndsAt.Equal(before[0].EndsAt) {
		t.Errorf("應該從現在開始保留 A2，結束時間不變：%+v", holds)
	}

	// 桌子是從現在開始保留的，再改電話時不能改回訂位的時間，否則會和上一組客人重疊。
	phone.TableIds, phone.PartySize = &[]uuid.UUID{a2}, 4
	apitest.Want[any](t, f.API, http.StatusNoContent, update(id, phone))
	if again := f.held(t, id); len(again) != 1 || !again[0].StartsAt.Equal(holds[0].StartsAt) {
		t.Errorf("保留的時間不應該改變：%+v", again)
	}
	list := f.list(t, starts)
	if i := slices.IndexFunc(list, func(r apigen.Reservation) bool { return r.Id == id }); i < 0 ||
		!list[i].StartsAt.Equal(starts) || !slices.Equal(list[i].Tables, []string{"A2"}) {
		t.Errorf("訂位的時間不能改變：%+v", list)
	}
	// 原本的桌子放開了，別的客人可以馬上入座。
	apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: main + "/visits", As: amy, Body: apigen.SeatInput{PartySize: 2, TableIds: []uuid.UUID{a1}},
	})
}

func TestLatePartyGrows(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, starts := late(t, f)
	apitest.Want[any](t, f.API, http.StatusNoContent, update(id, input(starts, 4))) // A1 只有兩個座位
	if holds := f.held(t, id); len(holds) != 1 || holds[0].TableId != f.table(t, "A2") {
		t.Errorf("系統應該分配剛空出來的 A2：%+v", holds)
	}
}

func TestLateGuestCannotTakeBusyTable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, starts := late(t, f)
	a2 := f.table(t, "A2")
	visit := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: main + "/visits", As: amy, Body: apigen.SeatInput{PartySize: 4, TableIds: []uuid.UUID{a2}},
	}).Id
	apitest.WantError(t, f.API, http.StatusConflict, "table_unavailable", update(id, input(starts, 4, a2)))
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "POST", Path: main + "/visits/" + visit.String() + "/end", As: amy})

	// 空著，但在結束之前有下一組訂位。
	if _, err := f.DB.Admin.Exec(t.Context(), `
		WITH r AS (INSERT INTO reservations (brand_id, location_id, token_hash, starts_at, ends_at, party_size, guest_name, guest_phone)
		           SELECT brand_id, location_id, 'next', now() + interval '1 hour', now() + interval '2 hours', 4, 'x', 'x'
		           FROM dining_tables WHERE id = $1 RETURNING *)
		INSERT INTO table_holds (brand_id, location_id, table_id, reservation_id, period)
		SELECT brand_id, location_id, $1, id, tstzrange(starts_at, ends_at) FROM r`, a2); err != nil {
		t.Fatal(err)
	}
	apitest.WantError(t, f.API, http.StatusConflict, "table_unavailable", update(id, input(starts, 4, a2)))
	if holds := f.held(t, id); len(holds) != 1 || holds[0].TableId != f.table(t, "A1") {
		t.Errorf("換不成的時候要留在原本的桌子：%+v", holds)
	}
}

// 訂位還沒開始時，換過去的桌子從訂位的時間才開始保留，在那之前別人仍然可以用。
func TestChangingTablesInAdvance(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := tomorrow(t, 18, 0)
	id := f.create(t, input(at, 2, f.table(t, "A1")))
	apitest.Want[any](t, f.API, http.StatusNoContent, update(id, input(at, 2, f.table(t, "A2"))))
	if holds := f.day(t, at).Holds; len(holds) != 1 || holds[0].TableId != f.table(t, "A2") || !holds[0].StartsAt.Equal(at) {
		t.Errorf("應該從訂位的時間開始保留 A2：%+v", holds)
	}
}

// 忘記處理的訂位，連用餐時間都過了：仍然可以修改，桌子以整段訂位時間為準。
func TestChangingTablesAfterTheEnd(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id := f.create(t, input(tomorrow(t, 18, 0), 2, f.table(t, "A1")))
	var starts time.Time
	if err := f.DB.Admin.QueryRow(t.Context(), `UPDATE reservations
		SET starts_at = now() - interval '3 hours', ends_at = now() - interval '90 minutes' WHERE id = $1 RETURNING starts_at`, id).Scan(&starts); err != nil {
		t.Fatal(err)
	}
	apitest.Want[any](t, f.API, http.StatusNoContent, update(id, input(starts, 2, f.table(t, "A2"))))
	list := f.list(t, starts)
	if i := slices.IndexFunc(list, func(r apigen.Reservation) bool { return r.Id == id }); i < 0 || !slices.Equal(list[i].Tables, []string{"A2"}) {
		t.Errorf("應該換到 A2：%+v", list)
	}
}
