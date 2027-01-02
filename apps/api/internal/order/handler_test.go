package order_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

const (
	amy  = "amy@example.com" // sushi-go 的管理者
	ben  = "ben@example.com" // 另一個品牌的管理者
	main = "/brands/sushi-go/locations/main"
)

type fixture struct {
	*apitest.API
	table, category, salmon uuid.UUID
}

// setup 建立一張桌子與一道 60 元的鮭魚。
func setup(t *testing.T) fixture {
	t.Helper()
	f := fixture{API: apitest.New(t)}
	for owner, slug := range map[string]string{amy: "sushi-go", ben: "ben-shop"} {
		apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands", As: owner, Body: apigen.NewBrand{
			Slug: slug, Name: slug, DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"},
		}})
	}
	create := func(path string, body any) uuid.UUID {
		t.Helper()
		return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post(path, body)).Id
	}
	f.table = f.AddTable(t, main, amy, "A1", 4)
	f.category = create("/brands/sushi-go/menu/categories", apigen.CategoryInput{Name: "壽司"})
	f.salmon = create("/brands/sushi-go/menu/items", f.salmonAt(60))
	return f
}

func (f fixture) salmonAt(price int) apigen.MenuItemInput {
	return apigen.MenuItemInput{CategoryId: f.category, Name: "鮭魚", Price: price, OptionGroups: []apigen.MenuOptionGroupInput{}}
}

func post(path string, body any) apitest.Request {
	return apitest.Request{Method: "POST", Path: path, As: amy, Body: body}
}

// seat 讓一組客人入座，回傳來客的路徑與 QR code 裡的 token。
func (f fixture) seat(t *testing.T) (visit, token string) {
	t.Helper()
	id := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post(main+"/visits", apigen.SeatInput{PartySize: 2, TableIds: []uuid.UUID{f.table}})).Id
	visit = main + "/visits/" + id.String()
	link := apitest.Want[apigen.OrderLink](t, f.API, http.StatusCreated, post(visit+"/order-link", nil)).Url
	return visit, link[strings.LastIndex(link, "/")+1:]
}

func (f fixture) lines(quantity int) []apigen.OrderLineInput {
	return []apigen.OrderLineInput{{ItemId: f.salmon, Quantity: quantity, OptionIds: []uuid.UUID{}, Note: "不要芥末"}}
}

func (f fixture) guestOrder(token string, request uuid.UUID, quantity, total int) apitest.Request {
	return apitest.Request{Method: "POST", Path: "/visits/orders", Body: apigen.GuestOrderInput{
		Token: token, RequestId: request, Items: f.lines(quantity), ExpectedTotal: total,
	}}
}

func (f fixture) visit(t *testing.T, path string) apigen.Visit {
	t.Helper()
	return apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: path, As: amy})
}

func (f fixture) pending(t *testing.T) []apigen.Order {
	t.Helper()
	return apitest.Want[apigen.PendingOrders](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/orders", As: amy}).Orders
}

func served(item apigen.OrderItem, quantity int) apitest.Request {
	return apitest.Request{Method: "PUT", Path: main + "/order-items/" + item.Id.String() + "/served", As: amy, Body: apigen.ServedInput{
		Version: item.Version, ServedQuantity: quantity,
	}}
}

func cancel(item apigen.OrderItem, quantity int) apitest.Request {
	return post(main+"/order-items/"+item.Id.String()+"/cancel", apigen.CancelInput{Version: item.Version, Quantity: quantity})
}

func TestGuestOrders(t *testing.T) {
	f := setup(t)
	visit, token := f.seat(t)
	request := uuid.New()

	first := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.guestOrder(token, request, 2, 120)).Id
	t.Run("重送同一張訂單不會重複成立", func(t *testing.T) {
		again := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.guestOrder(token, request, 2, 120)).Id
		if again != first || len(f.visit(t, visit).Orders) != 1 {
			t.Errorf("應該回傳原本的訂單 %s，實際 %s", first, again)
		}
		var last int
		if err := f.DB.Admin.QueryRow(t.Context(), "SELECT max(last_order_number) FROM locations").Scan(&last); err != nil || last != 1 {
			t.Errorf("重送不應該用掉號碼：%d %v", last, err)
		}
		apitest.WantError(t, f.API, http.StatusConflict, "duplicate_request", post(main+"/orders", apigen.TakeoutOrderInput{
			CustomerName: "陳", RequestId: request, Items: f.lines(1), ExpectedTotal: 60,
		}))
	})

	t.Run("改價之後舊訂單不變，用舊價格送出會被拒絕", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: "/brands/sushi-go/menu/items/" + f.salmon.String(), As: amy, Body: f.salmonAt(70),
		})
		apitest.WantError(t, f.API, http.StatusConflict, "price_changed", f.guestOrder(token, uuid.New(), 1, 60))
		apitest.Want[any](t, f.API, http.StatusCreated, f.guestOrder(token, uuid.New(), 1, 70))
		if v := f.visit(t, visit); v.Charges.Total != 190 || v.Orders[0].Items[0].UnitPrice != 60 || v.Orders[0].PlacedBy != nil {
			t.Errorf("訂單不正確：%+v", v)
		}
	})

	t.Run("售完的不能點", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: main + "/availability/" + f.salmon.String(), As: amy, Body: apigen.AvailabilityInput{Availability: "sold_out"},
		})
		apitest.WantError(t, f.API, http.StatusConflict, "item_unavailable", f.guestOrder(token, uuid.New(), 1, 70))
	})

	t.Run("還有沒付的金額不能離席，全部取消後可以", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "visit_unpaid", post(visit+"/end", nil))
		for _, o := range f.visit(t, visit).Orders {
			apitest.Want[any](t, f.API, http.StatusNoContent, cancel(o.Items[0], o.Items[0].Quantity))
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, post(visit+"/end", nil))
		apitest.WantError(t, f.API, http.StatusConflict, "visit_ended", f.guestOrder(token, uuid.New(), 1, 70))
	})
}

// 有人拍下桌上的 QR code，在別的地方一直送單。
func TestGuestOrdersTooFast(t *testing.T) {
	const limit = 30
	f := setup(t)
	visit, token := f.seat(t)
	var last uuid.UUID
	for range limit {
		last = uuid.New()
		apitest.Want[any](t, f.API, http.StatusCreated, f.guestOrder(token, last, 1, 60))
	}

	t.Run("超過之後廚房不會收到", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusTooManyRequests, "too_many_orders", f.guestOrder(token, uuid.New(), 1, 60))
		if n := len(f.visit(t, visit).Orders); n != limit {
			t.Errorf("預期 %d 張，實際 %d", limit, n)
		}
	})
	t.Run("重送最後一張仍然得到原本那一張", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusCreated, f.guestOrder(token, last, 1, 60))
	})
	t.Run("店員可以幫這一桌點餐", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/orders", apigen.OrderInput{
			RequestId: uuid.New(), Items: f.lines(1), ExpectedTotal: 60,
		}))
	})
	t.Run("過一段時間可以繼續點", func(t *testing.T) {
		if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE orders SET created_at = created_at - interval '10 minutes'"); err != nil {
			t.Fatal(err)
		}
		apitest.Want[any](t, f.API, http.StatusCreated, f.guestOrder(token, uuid.New(), 1, 60))
	})
}

func TestOrderProgress(t *testing.T) {
	f := setup(t)
	visit, _ := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/orders", apigen.OrderInput{RequestId: uuid.New(), Items: f.lines(3), ExpectedTotal: 180}))
	apitest.Want[any](t, f.API, http.StatusCreated, post(main+"/orders", apigen.TakeoutOrderInput{
		CustomerName: "陳小姐", RequestId: uuid.New(), Items: f.lines(1), ExpectedTotal: 60,
	}))

	orders := f.pending(t)
	if len(orders) != 2 || orders[0].Number != 1 || orders[1].Number != 2 {
		t.Fatalf("應該依序有兩張訂單：%+v", orders)
	}
	if o := orders[0]; len(o.Tables) != 1 || o.Tables[0] != "A1" || o.PlacedBy == nil || *o.PlacedBy != "Owner" {
		t.Errorf("內用訂單不正確：%+v", o)
	}
	if o := orders[1]; o.VisitId != nil || o.CustomerName == nil || *o.CustomerName != "陳小姐" {
		t.Errorf("外帶訂單不正確：%+v", o)
	}

	item := orders[0].Items[0]
	apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "quantity_exceeded", served(item, 4))
	apitest.Want[any](t, f.API, http.StatusNoContent, served(item, 2))

	t.Run("別人先改過就要重新確認", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "order_changed", served(item, 3))
		apitest.WantError(t, f.API, http.StatusConflict, "order_changed", cancel(item, 1))
	})

	item = f.pending(t)[0].Items[0]
	t.Run("已經上菜的不能取消", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "quantity_exceeded", cancel(item, 2))
		apitest.Want[any](t, f.API, http.StatusNoContent, cancel(item, 1))
	})

	t.Run("上完的訂單離開清單，取消會留下操作紀錄", func(t *testing.T) {
		if orders := f.pending(t); len(orders) != 1 || orders[0].CustomerName == nil {
			t.Errorf("只應該剩外帶訂單：%+v", orders)
		}
		if v := f.visit(t, visit); v.Charges.Total != 120 {
			t.Errorf("總額應該扣掉取消的：%d", v.Charges.Total)
		}
		var item, quantity string
		if err := f.DB.Admin.QueryRow(t.Context(),
			"SELECT detail->>'item', detail->>'quantity' FROM audit_logs WHERE action = 'order_item_cancelled'").Scan(&item, &quantity); err != nil {
			t.Fatal(err)
		}
		if item != "鮭魚" || quantity != "1" {
			t.Errorf("操作紀錄不正確：%s × %s", item, quantity)
		}
	})

	t.Run("別的品牌不能操作", func(t *testing.T) {
		r := served(item, 0)
		r.As = ben
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", r)
		r.As, r.Path = ben, strings.Replace(r.Path, "sushi-go", "ben-shop", 1)
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", r)
	})
}

// 離席和點餐同時發生時，點餐要等離席完成，看到已經離席而失敗，不會留下沒人付錢的訂單。
func TestOrderWaitsForLeaving(t *testing.T) {
	f := setup(t)
	_, token := f.seat(t)

	tx, err := f.DB.Admin.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), "UPDATE visits SET left_at = now()"); err != nil {
		t.Fatal(err)
	}

	done := make(chan int, 1)
	go func() { done <- f.Do(t, f.guestOrder(token, uuid.New(), 1, 60)).Code }()
	f.WaitUntilBlocked(t, done)
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if code := <-done; code != http.StatusConflict {
		t.Errorf("已經離席：預期 409，收到 %d", code)
	}
}

// 客人已經走了，廚房不用再做；同一張桌子可能已經坐了下一組客人，照單子送會送錯。
func TestKitchenStopsWhenGuestsLeave(t *testing.T) {
	f := setup(t)
	visit, _ := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/orders", apigen.OrderInput{RequestId: uuid.New(), Items: f.lines(1), ExpectedTotal: 60}))
	apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/checkout", apigen.CheckoutInput{ExpectedTotal: 60, Method: "cash"}))
	if n := len(f.pending(t)); n != 1 {
		t.Fatalf("付清但還沒上菜，要留在清單上：%d", n)
	}
	apitest.Want[any](t, f.API, http.StatusNoContent, post(visit+"/end", nil))
	if orders := f.pending(t); len(orders) != 0 {
		t.Errorf("離席後不應該再出餐：%+v", orders)
	}
}
