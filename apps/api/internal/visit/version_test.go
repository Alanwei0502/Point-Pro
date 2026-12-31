package visit_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

// 點餐頁有變動才重新讀取，情境見 https://github.com/Alanwei0502/takotable/issues/112。
func TestGuestPageVersion(t *testing.T) {
	const brand = "/brands/sushi-go"
	f := setup(t)
	send := func(t *testing.T, method, path string, body any) {
		t.Helper()
		if res := f.Do(t, apitest.Request{Method: method, Path: path, As: amy, Body: body}); res.Code >= http.StatusBadRequest {
			t.Fatalf("%s %s 回傳 %d：%s", method, path, res.Code, res.Body)
		}
	}
	category := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post(brand+"/menu/categories", apigen.CategoryInput{Name: "壽司"})).Id
	salmonAt := func(price int) apigen.MenuItemInput {
		return apigen.MenuItemInput{CategoryId: category, Name: "鮭魚", Price: price, OptionGroups: []apigen.MenuOptionGroupInput{}}
	}
	salmon := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post(brand+"/menu/items", salmonAt(60))).Id
	order := func(t *testing.T, visit string, price int) {
		t.Helper()
		send(t, "POST", visit+"/orders", apigen.OrderInput{
			RequestId: uuid.New(), ExpectedTotal: price, Items: []apigen.OrderLineInput{{ItemId: salmon, Quantity: 1, OptionIds: []uuid.UUID{}}},
		})
	}
	soldOut := func(t *testing.T, location string) {
		t.Helper()
		send(t, "PUT", location+"/availability/"+salmon.String(), apigen.AvailabilityInput{Availability: "sold_out"})
	}

	visit, neighbour := f.seat(t, nil, f.a1), f.seat(t, nil, f.a2)
	token := f.qr(t, visit)
	page := func(t *testing.T) apigen.GuestVisit {
		t.Helper()
		return apitest.Want[apigen.GuestVisit](t, f.API, http.StatusOK, lookup(token))
	}
	firstItem := func(t *testing.T) (path string, version int) {
		t.Helper()
		item := page(t).Orders[0].Items[0]
		return main + "/order-items/" + item.Id.String(), item.Version
	}

	// 依序執行，後面的情境接著前面的狀態。
	for _, c := range []struct {
		name    string
		changed bool
		do      func(t *testing.T)
	}{
		{"沒有人做任何事", false, func(*testing.T) {}},
		{"別桌點餐", false, func(t *testing.T) { order(t, neighbour, 60) }},
		{"別家門市售完", false, func(t *testing.T) { soldOut(t, brand+"/locations/taipei") }},
		{"同桌的人點餐", true, func(t *testing.T) { order(t, visit, 60) }},
		{"上菜", true, func(t *testing.T) {
			path, version := firstItem(t)
			send(t, "PUT", path+"/served", apigen.ServedInput{ServedQuantity: 1, Version: version})
		}},
		{"退回後取消", true, func(t *testing.T) {
			path, version := firstItem(t)
			send(t, "PUT", path+"/served", apigen.ServedInput{ServedQuantity: 0, Version: version})
			send(t, "POST", path+"/cancel", apigen.CancelInput{Quantity: 1, Version: version + 1})
		}},
		{"店家改價", true, func(t *testing.T) { send(t, "PUT", brand+"/menu/items/"+salmon.String(), salmonAt(70)) }},
		{"換桌", true, func(t *testing.T) {
			send(t, "PUT", visit+"/tables", apigen.VisitTablesInput{TableIds: []uuid.UUID{f.a3}})
		}},
		{"門市開始使用 LINE Pay", true, func(t *testing.T) {
			send(t, "PUT", main+"/line-pay", apigen.LinePayInput{ChannelId: "1234567890", ChannelSecret: "secret"})
		}},
		{"結帳", true, func(t *testing.T) {
			order(t, visit, 70)
			before := page(t).Version
			send(t, "POST", visit+"/checkout", apigen.CheckoutInput{ExpectedTotal: 70, Method: "cash"})
			if page(t).Version == before {
				t.Error("只有結帳狀態改變時，版本也應該不同")
			}
		}},
		{"自己的門市售完", true, func(t *testing.T) { soldOut(t, main) }},
		{"離席", true, func(t *testing.T) { send(t, "POST", visit+"/end", nil) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := page(t).Version
			if before == "" {
				t.Fatal("沒有回傳版本")
			}
			c.do(t)
			if changed := page(t).Version != before; changed != c.changed {
				t.Errorf("版本是否改變：預期 %v，實際 %v", c.changed, changed)
			}
		})
	}
}
