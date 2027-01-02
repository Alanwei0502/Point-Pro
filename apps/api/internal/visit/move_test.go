package visit_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 用餐中換桌，情境見 https://github.com/Alanwei0502/takotable/issues/96。

func move(visit string, tables ...uuid.UUID) apitest.Request {
	return apitest.Request{Method: "PUT", Path: visit + "/tables", As: amy, Body: apigen.VisitTablesInput{TableIds: tables}}
}

// tablesOf 是現場畫面上這組客人使用中的桌號。
func (f fixture) tablesOf(t *testing.T, visit string) []string {
	t.Helper()
	names := []string{}
	for _, table := range f.floor(t).Tables {
		if table.VisitId != nil && strings.HasSuffix(visit, table.VisitId.String()) {
			names = append(names, table.Name)
		}
	}
	return names
}

func (f fixture) wantTables(t *testing.T, visit string, want ...string) {
	t.Helper()
	if got := f.tablesOf(t, visit); !slices.Equal(got, want) {
		t.Errorf("現場的桌位應該是 %v，實際 %v", want, got)
	}
	v := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: visit, As: amy})
	if !slices.Equal(v.Tables, want) {
		t.Errorf("來客的桌位應該是 %v，實際 %v", want, v.Tables)
	}
}

// orderFor 替這組客人點一份 60 元的鮭魚。
func (f fixture) orderFor(t *testing.T, visit string) {
	t.Helper()
	category := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post("/brands/sushi-go/menu/categories", apigen.CategoryInput{Name: "壽司"})).Id
	salmon := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post("/brands/sushi-go/menu/items", apigen.MenuItemInput{
		CategoryId: category, Name: "鮭魚", Price: 60, OptionGroups: []apigen.MenuOptionGroupInput{},
	})).Id
	apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/orders", apigen.OrderInput{
		RequestId: uuid.New(), ExpectedTotal: 60, Items: []apigen.OrderLineInput{{ItemId: salmon, Quantity: 1, OptionIds: []uuid.UUID{}}},
	}))
}

// minutesLeft 是這張桌子還會被佔用幾分鐘。
func (f fixture) minutesLeft(t *testing.T, table uuid.UUID) float64 {
	t.Helper()
	var minutes float64
	if err := f.DB.Admin.QueryRow(t.Context(),
		"SELECT extract(epoch FROM upper(period) - now()) / 60 FROM table_holds WHERE table_id = $1 AND visit_id IS NOT NULL", table).Scan(&minutes); err != nil {
		t.Fatal(err)
	}
	return minutes
}

// seatedAgo 把這組客人的入座時間改成一段時間之前。
func (f fixture) seatedAgo(t *testing.T, visit string, ago time.Duration) {
	t.Helper()
	if _, err := f.DB.Admin.Exec(t.Context(), `
		WITH h AS (UPDATE table_holds SET period = tstzrange(lower(period) - $2::interval, upper(period) - $2::interval) WHERE visit_id = $1)
		UPDATE visits SET seated_at = seated_at - $2::interval WHERE id = $1`, visit[strings.LastIndex(visit, "/")+1:], ago); err != nil {
		t.Fatal(err)
	}
}

func TestMoveTables(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit := f.seat(t, nil, f.a1)
	f.orderFor(t, visit)
	token := f.qr(t, visit)

	t.Run("點完餐後換到另一桌，訂單與 QR code 跟著客人", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, move(visit, f.a2))
		f.wantTables(t, visit, "A2")
		orders := apitest.Want[apigen.PendingOrders](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/orders", As: amy}).Orders
		if len(orders) != 1 || !slices.Equal(orders[0].Tables, []string{"A2"}) {
			t.Errorf("待出餐應該顯示 A2：%+v", orders)
		}
		if v := apitest.Want[apigen.GuestVisit](t, f.API, http.StatusOK, lookup(token)); v.Ended || v.Charges.Total != 60 || !slices.Equal(v.Tables, []string{"A2"}) {
			t.Errorf("顧客的點餐頁應該顯示 A2 與原本的訂單：%+v", v)
		}
	})

	t.Run("原本的桌子可以給別人坐", func(t *testing.T) {
		next := f.seat(t, nil, f.a1)
		apitest.Want[any](t, f.API, http.StatusNoContent, post(next+"/end", nil))
	})

	t.Run("加一張桌子，再還一張", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, move(visit, f.a2, f.a1))
		f.wantTables(t, visit, "A1", "A2")
		apitest.Want[any](t, f.API, http.StatusNoContent, move(visit, f.a1))
		f.wantTables(t, visit, "A1")
	})

	t.Run("重送同一個換桌，結果相同", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, move(visit, f.a1))
		f.wantTables(t, visit, "A1")
	})

	t.Run("結帳之後還能換，帳單顯示新的桌子；離席之後不能", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/checkout", apigen.CheckoutInput{ExpectedTotal: 60, Method: "cash"}))
		apitest.Want[any](t, f.API, http.StatusNoContent, move(visit, f.a3))
		bills := apitest.Want[apigen.BillDay](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/bills", As: amy}).Bills
		if len(bills) != 1 || !slices.Equal(bills[0].Tables, []string{"A3"}) {
			t.Errorf("帳單應該顯示 A3：%+v", bills)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, post(visit+"/end", nil))
		apitest.WantError(t, f.API, http.StatusConflict, "visit_ended", move(visit, f.a1))
		f.seat(t, nil, f.a3)
	})
}

func TestMoveRejected(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit := f.seat(t, nil, f.a1)
	f.seat(t, nil, f.a2)
	f.reserve(t, f.a3, -5*time.Minute)
	a4 := f.AddTable(t, main, amy, "A4", 4)
	elsewhere := f.AddTable(t, other, amy, "B1", 4)

	for name, c := range map[string]struct {
		status int
		code   string
		tables []uuid.UUID
	}{
		"有人坐的桌子":    {http.StatusConflict, "table_occupied", []uuid.UUID{a4, f.a2}},
		"正保留給訂位的桌子": {http.StatusConflict, "table_reserved", []uuid.UUID{a4, f.a3}},
		"別家門市的桌子":   {http.StatusNotFound, "not_found", []uuid.UUID{a4, elsewhere}},
		"不存在的桌子":    {http.StatusNotFound, "not_found", []uuid.UUID{a4, uuid.New()}},
		"沒有選桌子":     {http.StatusBadRequest, "invalid_request", []uuid.UUID{}},
		"重複選同一張":    {http.StatusBadRequest, "invalid_request", []uuid.UUID{a4, a4}},
	} {
		t.Run(name+"：留在原本的桌子", func(t *testing.T) {
			apitest.WantError(t, f.API, c.status, c.code, move(visit, c.tables...))
			f.wantTables(t, visit, "A1")
		})
	}

	t.Run("別的門市與品牌不能換", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", move(strings.Replace(visit, main, other, 1), elsewhere))
		r := move(visit, a4)
		r.As = ben
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", r)
		f.wantTables(t, visit, "A1")
	})
}

func TestMoveKeepsExpectedEnd(t *testing.T) {
	t.Parallel()
	f := setup(t)
	near := func(t *testing.T, table uuid.UUID, want float64) {
		t.Helper()
		if got := f.minutesLeft(t, table); got < want-1 || got > want+1 {
			t.Errorf("應該再佔用 %.0f 分鐘，實際 %.1f 分鐘", want, got)
		}
	}
	visit := f.seat(t, nil, f.a1)
	f.seatedAgo(t, visit, time.Hour) // 用餐時間是 90 分鐘

	t.Run("不重新計算用餐時間", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, move(visit, f.a2))
		near(t, f.a2, 30)
	})

	t.Run("只能坐到下一筆訂位開始", func(t *testing.T) {
		f.reserve(t, f.a3, 10*time.Minute)
		apitest.Want[any](t, f.API, http.StatusNoContent, move(visit, f.a3))
		near(t, f.a3, 10)
	})

	t.Run("坐超時的客人也能加一張桌子，原本的不受影響", func(t *testing.T) {
		f.seatedAgo(t, visit, 2*time.Hour)
		apitest.Want[any](t, f.API, http.StatusNoContent, move(visit, f.a1, f.a3))
		f.wantTables(t, visit, "A1", "A3")
		near(t, f.a3, -110)
		apitest.WantError(t, f.API, http.StatusConflict, "table_occupied", seat(nil, f.a1))
		apitest.Want[any](t, f.API, http.StatusNoContent, post(visit+"/end", nil))
		f.seat(t, nil, f.a1)
	})
}

func TestMovingTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)
	first, second := f.seat(t, nil, f.a1), f.seat(t, nil, f.a2)

	t.Run("兩組客人同時換到同一張桌子，只有一組成功", func(t *testing.T) {
		codes := f.Together(t, "locations", move(first, f.a3), move(second, f.a3))
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusNoContent, http.StatusConflict}) {
			t.Errorf("狀態碼不正確：%v", codes)
		}
		if used := len(f.tablesOf(t, first)) + len(f.tablesOf(t, second)); used != 2 {
			t.Errorf("兩組應該各有一張桌子，實際共 %d 張", used)
		}
	})

	t.Run("換桌的同時離席，不會留下沒有人卻使用中的桌子", func(t *testing.T) {
		a4 := f.AddTable(t, main, amy, "A4", 4)
		codes := f.Together(t, "visits", move(first, a4), post(first+"/end", nil))
		if codes[1] != http.StatusNoContent || (codes[0] != http.StatusNoContent && codes[0] != http.StatusConflict) {
			t.Errorf("狀態碼不正確：%v", codes)
		}
		f.seat(t, nil, a4)
	})
}
