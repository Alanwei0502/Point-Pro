package order_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 尖峰時段現場會遇到的點餐與出餐情境，見 docs/scenarios.md。

func (f fixture) takeout(t *testing.T, name string, items []apigen.OrderLineInput, total int) string {
	t.Helper()
	id := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post(main+"/orders", apigen.TakeoutOrderInput{
		CustomerName: name, RequestId: uuid.New(), Items: items, ExpectedTotal: total,
	})).Id
	return main + "/orders/" + id.String()
}

func pay(total int) apigen.CheckoutInput {
	return apigen.CheckoutInput{ExpectedTotal: total, Method: apigen.CheckoutInputMethodCash}
}

func TestServing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, _ := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/orders", apigen.OrderInput{RequestId: uuid.New(), Items: f.lines(2), ExpectedTotal: 120}))

	t.Run("按錯上菜可以退回，退回之後就能取消", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, served(f.pending(t)[0].Items[0], 2))
		if orders := f.pending(t); len(orders) != 0 {
			t.Fatalf("上完就離開清單：%+v", orders)
		}
		item := f.visit(t, visit).Orders[0].Items[0]
		apitest.Want[any](t, f.API, http.StatusNoContent, served(item, 1))
		orders := f.pending(t)
		if len(orders) != 1 || orders[0].Items[0].ServedQuantity != 1 {
			t.Fatalf("退回之後要回到清單：%+v", orders)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, cancel(orders[0].Items[0], 1))
		if v := f.visit(t, visit); v.Charges.Total != 60 {
			t.Errorf("只需要付上了的一份：%d", v.Charges.Total)
		}
	})

	t.Run("兩位店員同時按上菜，只有一位成功", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/orders", apigen.OrderInput{RequestId: uuid.New(), Items: f.lines(2), ExpectedTotal: 120}))
		item := f.pending(t)[0].Items[0]
		codes := f.Together(t, "order_items", served(item, 1), served(item, 1))
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusNoContent, http.StatusConflict}) {
			t.Errorf("狀態碼不正確：%v", codes)
		}
		if got := f.pending(t)[0].Items[0].ServedQuantity; got != 1 {
			t.Errorf("只應該上一份：%d", got)
		}
	})

	t.Run("兩位店員同時取消同一份餐點，只取消一份", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/orders", apigen.OrderInput{RequestId: uuid.New(), Items: f.lines(3), ExpectedTotal: 180}))
		before := f.visit(t, visit)
		item := before.Orders[len(before.Orders)-1].Items[0]
		codes := f.Together(t, "order_items", cancel(item, 1), cancel(item, 1))
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusNoContent, http.StatusConflict}) {
			t.Errorf("狀態碼不正確：%v", codes)
		}
		if v := f.visit(t, visit); v.Charges.Total != before.Charges.Total-60 {
			t.Errorf("只能少一份的錢：%d → %d", before.Charges.Total, v.Charges.Total)
		}
	})

	t.Run("廚房上菜的同時取消，只有一邊成功", func(t *testing.T) {
		item := f.pending(t)[0].Items[0]
		codes := f.Together(t, "order_items", served(item, 2), cancel(item, 1))
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusNoContent, http.StatusConflict}) {
			t.Errorf("狀態碼不正確：%v", codes)
		}
	})
}

func TestTakeout(t *testing.T) {
	t.Parallel()
	f := setup(t)

	t.Run("先付款再取餐：給完餐才離開清單", func(t *testing.T) {
		order := f.takeout(t, "陳小姐", f.lines(1), 60)
		apitest.Want[any](t, f.API, http.StatusCreated, post(order+"/checkout", pay(60)))
		orders := f.pending(t)
		if len(orders) != 1 || !orders[0].Paid {
			t.Fatalf("付了錢還沒拿到餐點：%+v", orders)
		}
		apitest.WantError(t, f.API, http.StatusConflict, "already_paid", cancel(orders[0].Items[0], 1))
		apitest.Want[any](t, f.API, http.StatusNoContent, served(orders[0].Items[0], 1))
		if orders := f.pending(t); len(orders) != 0 {
			t.Errorf("付清而且給完就離開清單：%+v", orders)
		}
	})

	t.Run("客人沒來拿，全部取消後離開清單，也不用付錢", func(t *testing.T) {
		order := f.takeout(t, "林先生", f.lines(2), 120)
		apitest.Want[any](t, f.API, http.StatusNoContent, cancel(f.pending(t)[0].Items[0], 2))
		if orders := f.pending(t); len(orders) != 0 {
			t.Errorf("全部取消就離開清單：%+v", orders)
		}
		apitest.WantError(t, f.API, http.StatusConflict, "nothing_to_pay", post(order+"/checkout", pay(0)))
	})

	t.Run("免費的餐點給完就離開清單，不用結帳", func(t *testing.T) {
		tea := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post("/brands/sushi-go/menu/items", apigen.MenuItemInput{
			CategoryId: f.category, Name: "招待熱茶", Price: 0, OptionGroups: []apigen.MenuOptionGroupInput{},
		})).Id
		f.takeout(t, "王小姐", []apigen.OrderLineInput{{ItemId: tea, Quantity: 1, OptionIds: []uuid.UUID{}}}, 0)
		apitest.Want[any](t, f.API, http.StatusNoContent, served(f.pending(t)[0].Items[0], 1))
		if orders := f.pending(t); len(orders) != 0 {
			t.Errorf("沒有錢要付，給完就離開清單：%+v", orders)
		}
	})
}

func TestOrderingTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, token := f.seat(t)

	t.Run("同桌的人同時點餐，每一張都成立，號碼不重複", func(t *testing.T) {
		requests := make([]apitest.Request, 5)
		for i := range requests {
			requests[i] = f.guestOrder(token, uuid.New(), 1, 60)
		}
		if codes := f.Together(t, "locations", requests...); slices.ContainsFunc(codes, func(c int) bool { return c != http.StatusCreated }) {
			t.Fatalf("都應該成立：%v", codes)
		}
		var numbers []int
		for _, o := range f.visit(t, visit).Orders {
			numbers = append(numbers, o.Number)
		}
		if slices.Sort(numbers); !slices.Equal(numbers, []int{1, 2, 3, 4, 5}) {
			t.Errorf("號碼不正確：%v", numbers)
		}
	})

	t.Run("網路不穩，同一張訂單同時送出很多次，只成立一張", func(t *testing.T) {
		same := f.guestOrder(token, uuid.New(), 1, 60)
		if codes := f.Together(t, "locations", same, same, same, same); slices.ContainsFunc(codes, func(c int) bool { return c != http.StatusCreated }) {
			t.Errorf("每一次都要回傳成立的那一張：%v", codes)
		}
		if n := len(f.visit(t, visit).Orders); n != 6 {
			t.Errorf("應該只多一張：%d", n)
		}
	})
}

func TestOrderNumbers(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.Subscribe(t, "sushi-go", amy)
	apitest.Want[any](t, f.API, http.StatusCreated, post("/brands/sushi-go/locations", apigen.Location{Slug: "taipei", Name: "台北店"}))
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE locations SET last_order_number = 998 WHERE slug = 'main'"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		f.takeout(t, "陳", f.lines(1), 60)
	}
	if orders := f.pending(t); orders[0].Number != 999 || orders[1].Number != 1 {
		t.Errorf("999 之後回到 1，而且先點的仍然在前面：%d、%d", orders[0].Number, orders[1].Number)
	}

	taipei := strings.Replace(main, "/main", "/taipei", 1)
	apitest.Want[any](t, f.API, http.StatusCreated, post(taipei+"/orders", apigen.TakeoutOrderInput{
		CustomerName: "林", RequestId: uuid.New(), Items: f.lines(1), ExpectedTotal: 60,
	}))
	orders := apitest.Want[apigen.PendingOrders](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: taipei + "/orders", As: amy}).Orders
	if len(orders) != 1 || orders[0].Number != 1 {
		t.Errorf("每家門市各自編號，也看不到別家的訂單：%+v", orders)
	}
}

func TestOrderKeepsWhatWasOrdered(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, token := f.seat(t)
	item := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post("/brands/sushi-go/menu/items", apigen.MenuItemInput{
		CategoryId: f.category, Name: "紅茶", Price: 40, OptionGroups: []apigen.MenuOptionGroupInput{
			{Name: "加料", MinSelect: 0, MaxSelect: 2, Options: []apigen.MenuOptionInput{{Name: "珍珠", PriceDelta: 10}, {Name: "椰果", PriceDelta: 5}}},
		},
	})).Id
	var pearl uuid.UUID
	for _, i := range apitest.Want[apigen.ShopMenu](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/shops/sushi-go/locations/main/menu"}).Categories[0].Items {
		if i.Id == item {
			pearl = i.OptionGroups[0].Options[0].Id
		}
	}
	apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/visits/orders", Body: apigen.GuestOrderInput{
		Token: token, RequestId: uuid.New(), ExpectedTotal: 100,
		Items: []apigen.OrderLineInput{{ItemId: item, Quantity: 2, OptionIds: []uuid.UUID{pearl}, Note: "一杯去冰"}},
	}})

	// 用餐到一半，管理者把餐點下架刪除。
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: "/brands/sushi-go/menu/items/" + item.String(), As: amy})
	v := f.visit(t, visit)
	got := v.Orders[0].Items[0]
	if v.Charges.Total != 100 || got.Name != "紅茶" || got.UnitPrice != 50 || got.Note != "一杯去冰" ||
		!slices.Equal(got.Options, []apigen.OrderItemOption{{Group: "加料", Name: "珍珠", PriceDelta: 10}}) {
		t.Errorf("訂單要保留下單當時的內容：%+v", v)
	}
	apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/checkout", pay(100)))
}

func TestOrderRejected(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, token := f.seat(t)
	order := func(items []apigen.OrderLineInput, total int) apitest.Request {
		return post(visit+"/orders", apigen.OrderInput{RequestId: uuid.New(), Items: items, ExpectedTotal: total})
	}

	t.Run("份數、備註與行數的上限", func(t *testing.T) {
		long := f.lines(1)
		long[0].Note = strings.Repeat("辣", 101)
		for name, items := range map[string][]apigen.OrderLineInput{
			"沒有品項": {}, "0 份": f.lines(0), "100 份": f.lines(100), "負的份數": f.lines(-1), "備註太長": long, "51 行": slices.Repeat(f.lines(1), 51),
		} {
			if rec := f.Do(t, order(items, 60)); rec.Code != http.StatusBadRequest {
				t.Errorf("%s：預期 400，收到 %d", name, rec.Code)
			}
		}
		apitest.Want[any](t, f.API, http.StatusCreated, order(f.lines(99), 5940))
	})

	t.Run("其中一道售完，整張訂單都不成立", func(t *testing.T) {
		tuna := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post("/brands/sushi-go/menu/items", apigen.MenuItemInput{
			CategoryId: f.category, Name: "鮪魚", Price: 80, OptionGroups: []apigen.MenuOptionGroupInput{},
		})).Id
		both := append(f.lines(1), apigen.OrderLineInput{ItemId: tuna, Quantity: 1, OptionIds: []uuid.UUID{}})
		for _, a := range []apigen.Availability{"sold_out", "hidden"} {
			apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
				Method: "PUT", Path: main + "/availability/" + tuna.String(), As: amy, Body: apigen.AvailabilityInput{Availability: a},
			})
			apitest.WantError(t, f.API, http.StatusConflict, "item_unavailable", order(both, 140)) // 店員點也一樣
		}
		if n := len(f.visit(t, visit).Orders); n != 1 {
			t.Errorf("不能留下一半的訂單：%d", n)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: main + "/availability/" + tuna.String(), As: amy, Body: apigen.AvailabilityInput{Availability: "available"},
		})
		apitest.Want[any](t, f.API, http.StatusCreated, order(both, 140))
	})

	t.Run("下一組客人不能用上一組的 QR code 點餐", func(t *testing.T) {
		for _, o := range f.visit(t, visit).Orders {
			for _, i := range o.Items {
				apitest.Want[any](t, f.API, http.StatusNoContent, cancel(i, i.Quantity))
			}
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, post(visit+"/end", nil))
		next, _ := f.seat(t)
		apitest.WantError(t, f.API, http.StatusConflict, "visit_ended", f.guestOrder(token, uuid.New(), 1, 60))
		if v := f.visit(t, next); len(v.Orders) != 0 {
			t.Errorf("不能算到下一組客人頭上：%+v", v.Orders)
		}
	})
}

// 外帶做好了一直沒有人來拿：過了幾天仍然要找得到，才能收錢或取消。
func TestUnpaidTakeoutStays(t *testing.T) {
	t.Parallel()
	f := setup(t)
	old := f.takeout(t, "陳小姐", f.lines(1), 60)
	paid := f.takeout(t, "林先生", f.lines(1), 60)
	apitest.Want[any](t, f.API, http.StatusCreated, post(paid+"/checkout", pay(60)))
	apitest.Want[any](t, f.API, http.StatusNoContent, served(f.pending(t)[0].Items[0], 1))
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE orders SET created_at = now() - interval '3 days'"); err != nil {
		t.Fatal(err)
	}
	f.takeout(t, "王小姐", f.lines(1), 60)
	names := func() (names []string) {
		for _, o := range f.pending(t) {
			names = append(names, *o.CustomerName)
		}
		return names
	}

	t.Run("還沒結帳的一直都在，已經付款的舊訂單不列", func(t *testing.T) {
		if got := names(); !slices.Equal(got, []string{"陳小姐", "王小姐"}) {
			t.Errorf("清單不正確：%v", got)
		}
	})

	t.Run("結帳之後離開，帳單作廢又回來", func(t *testing.T) {
		bill := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post(old+"/checkout", pay(60))).Id
		if got := names(); !slices.Equal(got, []string{"王小姐"}) {
			t.Errorf("結帳之後不應該列出：%v", got)
		}
		manager := apigen.PinCredential{EmployeeNumber: "1", Pin: "274913"}
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: "/brands/sushi-go/pin", As: amy, Body: manager})
		apitest.Want[any](t, f.API, http.StatusNoContent, post(main+"/bills/"+bill.String()+"/void", manager))
		if got := names(); !slices.Equal(got, []string{"陳小姐", "王小姐"}) {
			t.Errorf("作廢之後要能重新結帳：%v", got)
		}
	})

	t.Run("客人沒來，全部取消之後離開", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, served(f.pending(t)[0].Items[0], 0))
		apitest.Want[any](t, f.API, http.StatusNoContent, cancel(f.pending(t)[0].Items[0], 1))
		if got := names(); !slices.Equal(got, []string{"王小姐"}) {
			t.Errorf("取消之後不應該列出：%v", got)
		}
	})
}
