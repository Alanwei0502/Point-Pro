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

func at(id uuid.UUID, name string, x, y, size int) apigen.Table {
	return apigen.Table{Id: id, Name: name, Capacity: 4, OnlineBookable: true, Placement: apigen.TablePlacement{
		X: x, Y: y, Width: size, Height: size, Shape: apigen.ShapeRound,
	}}
}

// savePlan 儲存 10×8 的座位圖。
func savePlan(as, brand string, fixtures []apigen.FloorFixture, removed []uuid.UUID, tables ...apigen.Table) apitest.Request {
	// nil 會變成 JSON 的 null，不符合契約。
	if fixtures == nil {
		fixtures = []apigen.FloorFixture{}
	}
	if removed == nil {
		removed = []uuid.UUID{}
	}
	if tables == nil {
		tables = []apigen.Table{}
	}
	return apitest.Request{Method: "PUT", Path: "/brands/" + brand + "/locations/main/floor-plan", As: as, Body: apigen.FloorPlanInput{
		Plan: apigen.FloorPlan{Columns: 10, Rows: 8, Fixtures: fixtures}, Tables: tables, RemovedTables: removed,
	}}
}

func (f fixture) tables(t *testing.T, as, brand string) map[string]apigen.Table {
	t.Helper()
	out := map[string]apigen.Table{}
	for _, x := range apitest.Want[[]apigen.Table](t, f.API, http.StatusOK, apitest.Request{
		Method: "GET", Path: "/brands/" + brand + "/locations/main/tables", As: as,
	}) {
		out[x.Name] = x
	}
	return out
}

func TestFloorPlan(t *testing.T) {
	f := setup(t)
	ok := func(t *testing.T, r apitest.Request) {
		t.Helper()
		apitest.Want[any](t, f.API, http.StatusNoContent, r)
	}
	// want 檢查門市的桌位正好是這幾張。
	want := func(t *testing.T, tables ...apigen.Table) {
		t.Helper()
		got := f.tables(t, amy, "sushi-go")
		for _, x := range tables {
			if got[x.Name] != x {
				t.Errorf("桌位 %s 應該是 %+v，收到 %+v", x.Name, x, got[x.Name])
			}
		}
		if len(got) != len(tables) {
			t.Errorf("應該有 %d 張桌子，收到 %+v", len(tables), got)
		}
	}
	plan := func(t *testing.T) apigen.FloorPlan {
		t.Helper()
		return apitest.Want[apigen.FloorPlan](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/floor-plan", As: amy})
	}
	start := f.tables(t, amy, "sushi-go")
	a1, a2, a3 := start["A1"].Id, start["A2"].Id, uuid.New()
	door := []apigen.FloorFixture{{Label: "門口", X: 0, Y: 0, Width: 4, Height: 1}}

	t.Run("新增、修改，重送結果不變", func(t *testing.T) {
		// 桌位可以貼齊邊界、彼此相鄰，也可以和固定設施重疊。
		tables := []apigen.Table{at(a1, "包廂", 0, 0, 2), at(a2, "A2", 2, 0, 6), at(a3, "A3", 8, 6, 2)}
		for range 2 {
			ok(t, savePlan(amy, "sushi-go", door, nil, tables...))
			want(t, tables...)
		}
		if p := plan(t); p.Columns != 10 || p.Rows != 8 || len(p.Fixtures) != 1 || p.Fixtures[0] != door[0] {
			t.Errorf("座位圖不正確：%+v", p)
		}
	})

	t.Run("可以互換桌號", func(t *testing.T) {
		tables := []apigen.Table{at(a1, "A2", 0, 0, 2), at(a2, "A3", 2, 0, 2), at(a3, "A1", 4, 0, 2)}
		ok(t, savePlan(amy, "sushi-go", nil, nil, tables...))
		want(t, tables...)
	})

	now := []apigen.Table{at(a1, "A1", 0, 0, 2), at(a2, "A2", 2, 0, 2), at(a3, "A3", 4, 0, 2)}
	ok(t, savePlan(amy, "sushi-go", nil, nil, now...))

	t.Run("超出範圍、重疊或重複的不能儲存，原本的座位圖不變", func(t *testing.T) {
		wall := []apigen.FloorFixture{{Label: "牆", X: 8, Y: 0, Width: 3, Height: 1}}
		for name, bad := range map[string]apitest.Request{
			"桌位超出右邊":  savePlan(amy, "sushi-go", door, nil, at(a1, "A1", 9, 0, 2)),
			"桌位超出下面":  savePlan(amy, "sushi-go", door, nil, at(a1, "A1", 0, 7, 2)),
			"固定設施超出":  savePlan(amy, "sushi-go", wall, nil, now...),
			"桌位重疊":    savePlan(amy, "sushi-go", door, nil, at(a1, "A1", 0, 0, 3), at(a2, "A2", 2, 2, 3)),
			"同一張桌子兩次": savePlan(amy, "sushi-go", door, nil, at(a1, "A1", 0, 0, 2), at(a1, "B1", 4, 4, 2)),
		} {
			t.Run(name, func(t *testing.T) {
				apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "floor_plan_invalid", bad)
			})
		}
		apitest.WantError(t, f.API, http.StatusConflict, "table_name_taken",
			savePlan(amy, "sushi-go", door, nil, now[0], now[1], at(a3, "A1", 4, 0, 2)))
		want(t, now...)
	})

	t.Run("編輯途中別人改過就不能儲存", func(t *testing.T) {
		// 別人剛新增的 A3 沒有列出來，不能當成要移除。
		apitest.WantError(t, f.API, http.StatusConflict, "floor_plan_outdated", savePlan(amy, "sushi-go", door, nil, now[:2]...))
		ok(t, savePlan(amy, "sushi-go", nil, []uuid.UUID{a3}, now[:2]...))
		// 別人剛移除的 A3 還列著，不能又把它加回來。
		apitest.WantError(t, f.API, http.StatusConflict, "floor_plan_outdated", savePlan(amy, "sushi-go", door, nil, now...))
		want(t, now[:2]...)
		if n := len(plan(t).Fixtures); n != 0 {
			t.Errorf("失敗時固定設施也不應該改變，收到 %d 個", n)
		}
	})

	t.Run("移除後可以重複使用桌號，重送結果不變", func(t *testing.T) {
		b := at(uuid.New(), "A3", 4, 0, 2)
		for range 2 {
			ok(t, savePlan(amy, "sushi-go", nil, []uuid.UUID{a2}, now[0], b))
			want(t, now[0], b)
		}
	})

	t.Run("動不到其他品牌的桌位", func(t *testing.T) {
		before := f.tables(t, amy, "sushi-go")["A1"]
		apitest.WantError(t, f.API, http.StatusConflict, "floor_plan_outdated", savePlan(ben, "ben-shop", nil, nil, at(a1, "X", 5, 5, 1)))
		ok(t, savePlan(ben, "ben-shop", nil, []uuid.UUID{a1}))
		if got := f.tables(t, amy, "sushi-go")["A1"]; got != before {
			t.Errorf("別的品牌改到了桌位：%+v", got)
		}
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", savePlan(ben, "sushi-go", nil, nil))
	})
}

func TestRemoveTableInUse(t *testing.T) {
	f := setup(t)
	start := f.tables(t, amy, "sushi-go")
	a1 := at(start["A1"].Id, "A1", 0, 0, 1)
	a1.Capacity = 2
	big := at(uuid.New(), "包廂", 4, 4, 2)
	big.Capacity = 10
	removed := []uuid.UUID{start["A2"].Id}
	apitest.Want[any](t, f.API, http.StatusNoContent, savePlan(amy, "sushi-go", nil, removed, a1, big))

	remove := savePlan(amy, "sushi-go", nil, []uuid.UUID{big.Id}, a1)
	refused := func(why string) {
		t.Helper()
		e := apitest.Want[apigen.Error](t, f.API, http.StatusConflict, remove)
		if e.Code != "table_in_use" || e.Subject == nil || *e.Subject != "包廂" {
			t.Errorf("%s的桌子不能移除，而且要說是哪一張，收到 %+v", why, e)
		}
	}
	tok := f.book(t, tomorrow(t, 18, 0), 9)
	refused("之後還有訂位")
	apitest.Want[any](t, f.API, http.StatusNoContent, withToken("cancel", tok))

	apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: main + "/visits", As: amy, Body: apigen.SeatInput{PartySize: 9, TableIds: []uuid.UUID{big.Id}},
	})
	refused("還有客人")
	// 超過預計時間還沒離席，一樣有人坐。
	if _, err := f.DB.Admin.Exec(t.Context(),
		"UPDATE table_holds SET period = tstzrange(lower(period) - $1::interval, upper(period) - $1::interval)", 3*time.Hour); err != nil {
		t.Fatal(err)
	}
	refused("超時還沒離席")
	if len(f.tables(t, amy, "sushi-go")) != 2 {
		t.Error("桌子不應該被移除")
	}
}

// 併桌依座位圖上的距離，不是桌號：A3 在第一排最右邊，A4 在第二排最左邊。
func TestCombineNearestTables(t *testing.T) {
	t.Parallel()
	f := setup(t)
	a1, a5 := f.table(t, "A1"), uuid.New()
	apitest.Want[any](t, f.API, http.StatusNoContent, savePlan(amy, "sushi-go", nil, nil,
		at(a1, "A1", 0, 0, 2), at(f.table(t, "A2"), "A2", 3, 0, 2), at(uuid.New(), "A3", 6, 0, 2),
		at(uuid.New(), "A4", 0, 5, 2), at(a5, "A5", 3, 5, 2),
	))
	evening := tomorrow(t, 18, 0)
	f.create(t, input(evening, 8, a1, a5)) // 剩下 A2、A3、A4

	id := f.create(t, input(evening, 8))
	for _, r := range f.list(t, evening) {
		if r.Id == id && !slices.Equal(r.Tables, []string{"A2", "A3"}) {
			t.Errorf("應該併同一排的 A2、A3，實際 %v", r.Tables)
		}
	}
}

// migration 00016 替還沒擺放的桌位找位置。
func TestPlaceExistingTables(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	if _, err := f.DB.Migrations.DownTo(ctx, 14); err != nil {
		t.Fatal(err)
	}
	// 上面兩列是櫃檯，A1 已經擺好，還有 11 張沒擺。場地放不下，要自動加高。
	if _, err := f.DB.Admin.Exec(ctx, `
		UPDATE locations SET floor_columns = 8, floor_rows = 6 WHERE slug = 'main';
		INSERT INTO floor_fixtures (brand_id, location_id, label, x, y, width, height)
			SELECT brand_id, location_id, '櫃檯', 0, 0, 8, 2 FROM dining_tables WHERE name = 'A1';
		UPDATE dining_tables SET plan_x = 1, plan_y = 2, plan_width = 2, plan_height = 2 WHERE name = 'A1';
		UPDATE dining_tables SET plan_x = NULL, plan_y = NULL, plan_width = NULL, plan_height = NULL WHERE name = 'A2';
		INSERT INTO dining_tables (brand_id, location_id, name, capacity)
			SELECT brand_id, location_id, 'B' || n, 4 FROM dining_tables, generate_series(1, 10) n WHERE name = 'A1';`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DB.Migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}

	tables := f.tables(t, amy, "sushi-go")
	if len(tables) != 12 {
		t.Fatalf("應該有 12 張桌子，收到 %d", len(tables))
	}
	p := apitest.Want[apigen.FloorPlan](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/floor-plan", As: amy})
	in := apigen.FloorPlanInput{Plan: p, RemovedTables: []uuid.UUID{}}
	for _, x := range tables {
		if x.Placement.Y < 2 {
			t.Errorf("%s 擺到櫃檯上了：%+v", x.Name, x.Placement)
		}
		in.Tables = append(in.Tables, x)
	}
	// 儲存時會檢查沒有重疊、沒有超出範圍。
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: main + "/floor-plan", As: amy, Body: in})
}
