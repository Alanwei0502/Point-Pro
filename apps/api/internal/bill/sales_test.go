package bill_test

import (
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 店長在後台看營業額。情境見 https://github.com/Alanwei0502/takotable/issues/136。

func salesPath(days int) string { return main + "/sales?days=" + strconv.Itoa(days) }

func (f fixture) sales(t *testing.T, days int) apigen.Sales {
	t.Helper()
	return apitest.Want[apigen.Sales](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: salesPath(days), As: amy})
}

// sell 讓一組客人點餐、付款並離席，帳單成立在 at。
func (f fixture) sell(t *testing.T, at time.Time, in apigen.CheckoutInput, order apigen.OrderInput) (bill uuid.UUID, visit string) {
	t.Helper()
	visit = f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", order))
	bill = apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(visit+"/checkout", in)).Id
	apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))
	f.backdate(t, bill, at)
	return bill, visit
}

func today(t *testing.T) (midnight time.Time) {
	t.Helper()
	taipei, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	y, m, d := time.Now().In(taipei).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, taipei)
}

func TestSales(t *testing.T) {
	t.Parallel()
	f := setup(t)
	midnight := today(t)

	t.Run("還沒有帳單時全部是 0，每一天都在", func(t *testing.T) {
		s := f.sales(t, 7)
		if s.Total != 0 || s.BillCount != 0 || s.PreviousTotal != 0 || len(s.Methods) != 0 || len(s.Items) != 0 {
			t.Errorf("應該沒有營業額：%+v", s)
		}
		if len(s.Days) != 7 || s.Days[0].Date.String() != apitest.Date(midnight.AddDate(0, 0, -6)) || s.Days[6].Date.String() != apitest.Date(midnight) {
			t.Errorf("應該是包含今天的 7 天，舊的在前面：%+v", s.Days)
		}
	})

	f.sell(t, midnight, cash(60), f.order(1))
	f.sell(t, midnight.Add(-time.Second), card(120), f.order(2))
	voided, _ := f.sell(t, midnight, cash(300), f.order(5))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.void(voided, "1", good))
	f.sell(t, midnight.AddDate(0, 0, -6), cash(180), f.order(3))
	f.sell(t, midnight.AddDate(0, 0, -6).Add(-time.Second), cash(240), f.order(4)) // 7 天之前

	t.Run("以門市當地的午夜分日，不含作廢的帳單", func(t *testing.T) {
		s := f.sales(t, 7)
		totals := make([]int, 0, len(s.Days))
		for _, d := range s.Days {
			totals = append(totals, d.Total)
		}
		if !slices.Equal(totals, []int{180, 0, 0, 0, 0, 120, 60}) {
			t.Errorf("每天的金額不正確：%v", totals)
		}
		if s.Total != 360 || s.BillCount != 3 || s.Days[6].BillCount != 1 {
			t.Errorf("合計不正確：%+v", s)
		}
	})

	t.Run("各付款方式的金額加起來等於營業額", func(t *testing.T) {
		want := []apigen.SalesMethod{{Method: apigen.PaymentMethodCash, Total: 240}, {Method: apigen.PaymentMethodCard, Total: 120}}
		if got := f.sales(t, 7).Methods; !slices.Equal(got, want) {
			t.Errorf("付款方式不正確：%+v", got)
		}
	})

	t.Run("可以只看今天，或看最近 30 天", func(t *testing.T) {
		if s := f.sales(t, 1); s.Total != 60 || len(s.Days) != 1 {
			t.Errorf("今天不正確：%+v", s)
		}
		if s := f.sales(t, 30); s.Total != 600 || len(s.Days) != 30 {
			t.Errorf("30 天不正確：%+v", s)
		}
	})
}

func TestSalesComparedWithSameTime(t *testing.T) {
	t.Parallel()
	f := setup(t)
	now := time.Now()
	f.sell(t, now.AddDate(0, 0, -7).Add(-time.Minute), cash(60), f.order(1))
	// 上星期的今天，比現在晚的時間才賣出：今天還沒到這個時間，不能拿來比。
	f.sell(t, now.AddDate(0, 0, -7).Add(time.Minute), cash(120), f.order(2))

	s := f.sales(t, 7)
	if s.PreviousTotal != 60 {
		t.Errorf("前一段期間只能算到同一個時間：%d", s.PreviousTotal)
	}
}

func TestSalesAfterCheckoutAgain(t *testing.T) {
	t.Parallel()
	f := setup(t)
	midnight := today(t)
	bill, visit := f.sell(t, midnight.Add(-time.Hour), cash(60), f.order(1))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.void(bill, "1", good))
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", card(60)))

	s := f.sales(t, 7)
	if s.Days[5].Total != 60 || s.Days[6].Total != 0 || s.BillCount != 1 {
		t.Errorf("重新結帳要算在原本那一天：%+v", s.Days)
	}
	if len(s.Items) != 1 || s.Items[0].Quantity != 1 {
		t.Errorf("餐點不能因為重新結帳而算兩次：%+v", s.Items)
	}
}

func TestSalesItems(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var category uuid.UUID
	if err := f.DB.Admin.QueryRow(t.Context(), "SELECT id FROM menu_categories").Scan(&category); err != nil {
		t.Fatal(err)
	}
	size := apigen.MenuOptionGroupInput{Name: "份量", MinSelect: 0, MaxSelect: 1, Options: []apigen.MenuOptionInput{{Name: "加大", PriceDelta: 20}}}
	soup := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands/sushi-go/menu/items", As: amy, Body: apigen.MenuItemInput{
		CategoryId: category, Name: "味噌湯", Price: 40, OptionGroups: []apigen.MenuOptionGroupInput{size},
	}}).Id
	var large uuid.UUID
	if err := f.DB.Admin.QueryRow(t.Context(), "SELECT id FROM options WHERE name = '加大'").Scan(&large); err != nil {
		t.Fatal(err)
	}
	now := time.Now()

	// 內用：鮭魚 3 份取消 1 份，另外有一碗加大的湯。
	visit := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", apigen.OrderInput{RequestId: uuid.New(), ExpectedTotal: 240, Items: []apigen.OrderLineInput{
		{ItemId: f.salmon, Quantity: 3, OptionIds: []uuid.UUID{}},
		{ItemId: soup, Quantity: 1, OptionIds: []uuid.UUID{large}},
	}}))
	v := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: visit, Operator: f.operator})
	salmon := v.Orders[0].Items[slices.IndexFunc(v.Orders[0].Items, func(i apigen.OrderItem) bool { return i.Name == "鮭魚" })]
	apitest.Want[any](t, f.API, http.StatusNoContent, f.post(main+"/order-items/"+salmon.Id.String()+"/cancel", apigen.CancelInput{Version: salmon.Version, Quantity: 1}))
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(180)))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))

	// 改名之後再賣出一次外帶。
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: "/brands/sushi-go/menu/items/" + f.salmon.String(), As: amy, Body: apigen.MenuItemInput{
		CategoryId: category, Name: "炙燒鮭魚", Price: 60, OptionGroups: []apigen.MenuOptionGroupInput{},
	}})
	takeout := f.order(1)
	order := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(main+"/orders", apigen.TakeoutOrderInput{
		RequestId: takeout.RequestId, ExpectedTotal: takeout.ExpectedTotal, Items: takeout.Items, CustomerName: "王先生",
	})).Id
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(main+"/orders/"+order.String()+"/checkout", cash(60)))

	// 作廢與還沒結帳的都不算。
	voided, _ := f.sell(t, now, cash(540), f.order(9))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.void(voided, "1", good))
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(f.seat(t)+"/orders", f.order(9)))

	want := []apigen.SalesItem{{Name: "炙燒鮭魚", Quantity: 3, Total: 180}, {Name: "味噌湯", Quantity: 1, Total: 60}}
	s := f.sales(t, 7)
	if !slices.Equal(s.Items, want) {
		t.Errorf("熱銷餐點不正確：%+v", s.Items)
	}
	if s.Total != 240 {
		t.Errorf("餐點的金額加起來要等於營業額：%d", s.Total)
	}
}

func TestSalesRefused(t *testing.T) {
	t.Parallel()
	f := setup(t)
	apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", apitest.Request{Method: "GET", Path: salesPath(8), As: amy})
	apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", apitest.Request{Method: "GET", Path: salesPath(7), Operator: f.operator})
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "GET", Path: "/brands/sushi-go/locations/other/sales?days=7", As: amy})
}
