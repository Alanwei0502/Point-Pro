package bill_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

// 套餐的帳單。情境見 https://github.com/Alanwei0502/takotable/issues/187。

// orderSet 建立「雙人套餐」200 元，兩份鮭魚、第二份加價 30，並點 quantity 份。
func (f fixture) orderSet(t *testing.T, visit string, quantity int) {
	t.Helper()
	get := apitest.Request{Method: "GET", Path: "/brands/sushi-go/menu", As: amy}
	category := apitest.Want[apigen.Menu](t, f.API, http.StatusOK, get).Categories[0].Id
	group := func(name string, delta int) apigen.MenuSetGroupInput {
		return apigen.MenuSetGroupInput{Name: name, Count: 1, Choices: []apigen.MenuSetChoiceInput{{ItemId: f.salmon, PriceDelta: delta}}}
	}
	id := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: "/brands/sushi-go/menu/items", As: amy, Body: apigen.MenuItemInput{
			CategoryId: category, Name: "雙人套餐", Price: 200, OptionGroups: []apigen.MenuOptionGroupInput{},
			SetGroups: []apigen.MenuSetGroupInput{group("第一份", 0), group("第二份", 30)},
		},
	}).Id
	picks := []apigen.SetPick{}
	for _, i := range apitest.Want[apigen.Menu](t, f.API, http.StatusOK, get).Categories[0].Items {
		for _, g := range i.SetGroups {
			picks = append(picks, apigen.SetPick{ChoiceId: g.Choices[0].Id, OptionIds: []uuid.UUID{}})
		}
	}
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", apigen.OrderInput{
		RequestId: uuid.New(), ExpectedTotal: 230 * quantity, Items: []apigen.OrderLineInput{
			{ItemId: id, Quantity: quantity, OptionIds: []uuid.UUID{}, Picks: picks},
		},
	}))
}

func TestSetMealSales(t *testing.T) {
	t.Parallel()
	f, _, _ := setupCounter(t)
	visit := f.seat(t)
	f.orderSet(t, visit, 2)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))

	// 拆帳以整份套餐為單位；裡面的一道不能單獨分。
	items := f.visit(t, visit).Orders[0].Items
	if len(items) != 1 || len(items[0].Parts) != 2 {
		t.Fatalf("套餐應該是一項、裡面兩道：%+v", items)
	}
	salmon := f.visit(t, visit).Orders[1].Items[0].Id
	shares := func(first uuid.UUID) apigen.SplitInput {
		return apigen.SplitInput{ExpectedTotal: 520, Shares: &[][]apigen.ShareItem{
			{{ItemId: first, Quantity: 1}},
			{{ItemId: items[0].Id, Quantity: 1}, {ItemId: salmon, Quantity: 1}},
		}}
	}
	if status := f.Do(t, f.split(visit, shares(items[0].Parts[0].Id))).Code; status < 400 || status >= 500 {
		t.Errorf("套餐裡的一道不能單獨分：%d", status)
	}
	apitest.Want[any](t, f.API, http.StatusNoContent, f.split(visit, shares(items[0].Id)))
	if s := f.visit(t, visit).Shares; s[0].Total != 230 || s[1].Total != 290 {
		t.Errorf("每一份的金額不正確：%+v", s)
	}
	apitest.Want[any](t, f.API, http.StatusNoContent, f.cancelSplit(visit))

	yes := true
	in := cash(520)
	in.PrintReceipt = &yes
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", in))
	got := f.waiting(t)
	for _, line := range []string{"2× 雙人套餐|$460", "　鮭魚", "1× 鮭魚|$60", "總計|$520"} {
		if !strings.Contains(got, line) {
			t.Errorf("明細應該有 %q：\n%s", line, got)
		}
	}

	// 熱銷餐點：套餐算一項，裡面的兩份鮭魚不算。
	sold := map[string]apigen.SalesItem{}
	for _, i := range f.sales(t, 7).Items {
		sold[i.Name] = i
	}
	if len(sold) != 2 || sold["雙人套餐"].Quantity != 2 || sold["雙人套餐"].Total != 460 || sold["鮭魚"].Quantity != 1 || sold["鮭魚"].Total != 60 {
		t.Errorf("熱銷餐點不正確：%+v", sold)
	}
}
