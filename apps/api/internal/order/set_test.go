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

// setFixture 有一份 600 元的雙人套餐：牛排一份，飲料任選兩杯（紅茶，或加 20 元的拿鐵）。
type setFixture struct {
	kitchenFixture
	set, latte                    uuid.UUID
	pickSteak, pickTea, pickLatte uuid.UUID
}

func setupSet(t *testing.T) setFixture {
	t.Helper()
	f := setFixture{kitchenFixture: setupKitchen(t)}
	const items = "/brands/sushi-go/menu/items"
	create := func(in apigen.MenuItemInput) uuid.UUID {
		t.Helper()
		in.CategoryId = f.category
		return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post(items, in)).Id
	}
	f.latte = create(apigen.MenuItemInput{Name: "拿鐵", Price: 90, OptionGroups: []apigen.MenuOptionGroupInput{
		{Name: "加料", MinSelect: 0, MaxSelect: 1, Options: []apigen.MenuOptionInput{{Name: "珍珠", PriceDelta: 10}}},
	}})
	f.set = create(f.setMeal())
	for _, c := range apitest.Want[apigen.Menu](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/brands/sushi-go/menu", As: amy}).Categories {
		for _, i := range c.Items {
			if i.Id == f.set {
				f.pickSteak, f.pickTea, f.pickLatte = i.SetGroups[0].Choices[0].Id, i.SetGroups[1].Choices[0].Id, i.SetGroups[1].Choices[1].Id
			}
		}
	}
	return f
}

func (f setFixture) setMeal() apigen.MenuItemInput {
	return apigen.MenuItemInput{
		CategoryId: f.category, Name: "雙人套餐", Price: 600, OptionGroups: []apigen.MenuOptionGroupInput{},
		SetGroups: []apigen.MenuSetGroupInput{
			{Name: "主餐", Count: 1, Choices: []apigen.MenuSetChoiceInput{{ItemId: f.steak}}},
			{Name: "飲料", Count: 2, Choices: []apigen.MenuSetChoiceInput{{ItemId: f.tea}, {ItemId: f.latte, PriceDelta: 20}}},
		},
	}
}

func pick(choice uuid.UUID, options ...uuid.UUID) apigen.SetPick {
	return apigen.SetPick{ChoiceId: choice, OptionIds: append([]uuid.UUID{}, options...)}
}

// sets 是 n 份套餐，預設選牛排（三分熟）與兩杯紅茶，600 元。
func (f setFixture) sets(n int, picks ...apigen.SetPick) apigen.OrderLineInput {
	if picks == nil {
		picks = []apigen.SetPick{pick(f.pickSteak, f.rare), pick(f.pickTea), pick(f.pickTea)}
	}
	return apigen.OrderLineInput{ItemId: f.set, Quantity: n, OptionIds: []uuid.UUID{}, Picks: picks, Note: "分開裝"}
}

// placed 送出 n 份套餐，回傳訂單裡的那一項。
func (f setFixture) placed(t *testing.T, visit, token string, n int) apigen.OrderItem {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 600*n, f.sets(n)))
	return f.item(t, visit)
}

func (f setFixture) item(t *testing.T, visit string) apigen.OrderItem {
	t.Helper()
	orders := f.visit(t, visit).Orders
	items := orders[len(orders)-1].Items
	return items[len(items)-1]
}

func servedPart(p apigen.OrderItemPart, quantity int) apitest.Request {
	return served(apigen.OrderItem{Id: p.Id, Version: p.Version}, quantity)
}

func (f setFixture) setAvailability(t *testing.T, item uuid.UUID, a apigen.Availability) {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
		Method: "PUT", Path: main + "/availability/" + item.String(), As: amy, Body: apigen.AvailabilityInput{Availability: a},
	})
}

func TestOrderSetMeal(t *testing.T) {
	f := setupSet(t)
	visit, token := f.seat(t)

	t.Run("金額是套餐價加上加價與選項", func(t *testing.T) {
		pearl := apitest.Want[apigen.ShopMenu](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/shops/sushi-go/locations/main/menu"})
		var pearlID uuid.UUID
		for _, c := range pearl.Categories {
			for _, i := range c.Items {
				if i.Id == f.latte {
					pearlID = i.OptionGroups[0].Options[0].Id
				}
			}
		}
		line := f.sets(2, pick(f.pickLatte, pearlID), pick(f.pickTea), pick(f.pickSteak, f.rare))
		apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 1260, line)) // (600 + 20 + 10) × 2
		got := f.item(t, visit)
		if got.Name != "雙人套餐" || got.UnitPrice != 630 || got.Quantity != 2 || got.Note != "分開裝" {
			t.Errorf("套餐不正確：%+v", got)
		}
		var names []string
		for _, p := range got.Parts {
			names = append(names, p.Name)
			if p.Quantity != 2 {
				t.Errorf("%s 應該是 2 份：%+v", p.Name, p)
			}
		}
		// 依分組的順序排列，同一組照選的順序。
		if !slices.Equal(names, []string{"牛排", "拿鐵", "紅茶"}) {
			t.Errorf("內容不正確：%v", names)
		}
		if o := got.Parts[0].Options; len(o) != 1 || o[0].Name != "三分熟" {
			t.Errorf("裡面的餐點應該保留選項：%+v", o)
		}
		v := f.visit(t, visit)
		if v.Charges.Total != 1260 {
			t.Errorf("應付金額應該是 1260：%+v", v.Charges)
		}
	})

	steak, tea := pick(f.pickSteak, f.rare), pick(f.pickTea)
	plain := f.teas(1)
	plain.Picks = []apigen.SetPick{tea}
	withOption := f.sets(1)
	withOption.OptionIds = []uuid.UUID{f.rare}
	for name, line := range map[string]apigen.OrderLineInput{
		"都沒選":         {ItemId: f.set, Quantity: 1, OptionIds: []uuid.UUID{}},
		"少選一杯":        f.sets(1, steak, tea),
		"多選一杯":        f.sets(1, steak, tea, tea, tea),
		"主餐選兩份":       f.sets(1, steak, steak, tea, tea),
		"不存在的選擇":      f.sets(1, steak, tea, pick(uuid.New())),
		"牛排沒選熟度":      f.sets(1, pick(f.pickSteak), tea, tea),
		"紅茶帶了牛排的選項":   f.sets(1, steak, tea, pick(f.pickTea, f.rare)),
		"不是套餐卻選了內容":   plain,
		"選項放在套餐而不是牛排": withOption,
	} {
		t.Run(name, func(t *testing.T) {
			apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "option_selection_invalid", f.order(token, uuid.New(), 600, line))
		})
	}

	t.Run("看到的金額不同就拒絕", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "price_changed", f.order(token, uuid.New(), 599, f.sets(1)))
	})
	t.Run("選的飲料剛售完，整張訂單不成立", func(t *testing.T) {
		before := len(f.visit(t, visit).Orders)
		f.setAvailability(t, f.tea, apigen.SoldOut)
		apitest.WantError(t, f.API, http.StatusConflict, "item_unavailable", f.order(token, uuid.New(), 660, f.sets(1), apigen.OrderLineInput{ItemId: f.salmon, Quantity: 1, OptionIds: []uuid.UUID{}}))
		if n := len(f.visit(t, visit).Orders); n != before {
			t.Errorf("訂單不應該成立：%d → %d", before, n)
		}
		// 沒有選到售完的那一道，套餐仍然可以點。
		apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 640, f.sets(1, steak, pick(f.pickLatte), pick(f.pickLatte))))
		f.setAvailability(t, f.tea, apigen.Available)
	})
	t.Run("送出後套餐改名又改價，訂單不變", func(t *testing.T) {
		placed := f.placed(t, visit, token, 1)
		in := f.setMeal()
		in.Name, in.Price, in.SetGroups = "新套餐", 999, in.SetGroups[:1]
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: "/brands/sushi-go/menu/items/" + f.set.String(), As: amy, Body: in})
		if got := f.item(t, visit); got.Name != "雙人套餐" || got.UnitPrice != 600 || len(got.Parts) != 3 || got.Id != placed.Id {
			t.Errorf("已經成立的訂單不應該改變：%+v", got)
		}
	})
}

func TestSetMealInKitchen(t *testing.T) {
	f := setupSet(t)
	hot, bar := f.printer(t, "熱食"), f.printer(t, "吧台")
	f.assign(t, apigen.StationPrinter{StationId: &f.hot, PrinterId: hot}, apigen.StationPrinter{StationId: &f.bar, PrinterId: bar})
	visit, token := f.seat(t)
	item := f.placed(t, visit, token, 2)

	t.Run("每一道印到自己的出餐區，看得到是哪份套餐", func(t *testing.T) {
		atHot, atBar := f.take(t, hot), f.take(t, bar)
		if len(atHot) != 1 || !strings.Contains(atHot[0], "2× 牛排\n　雙人套餐\n　三分熟\n　備註：分開裝") || strings.Contains(atHot[0], "紅茶") {
			t.Errorf("熱食的單子不正確：%q", atHot)
		}
		if len(atBar) != 1 || strings.Count(atBar[0], "2× 紅茶\n　雙人套餐") != 2 || strings.Contains(atBar[0], "牛排") || strings.Contains(atBar[0], "× 雙人套餐") {
			t.Errorf("吧台的單子不正確：%q", atBar)
		}
	})
	pendingOf := func() int {
		t.Helper()
		return apitest.Want[apigen.Floor](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/floor", As: amy}).Visits[0].PendingQuantity
	}
	t.Run("還沒上的份數算裡面的每一道", func(t *testing.T) {
		if n := pendingOf(); n != 6 {
			t.Errorf("兩份套餐、每份三道應該是 6：%d", n)
		}
		for name, p := range map[string]apigen.OrderItemPart{"牛排": item.Parts[0], "紅茶": item.Parts[1]} {
			want := map[string]uuid.UUID{"牛排": f.hot, "紅茶": f.bar}[name]
			if p.Name != name || p.StationId == nil || *p.StationId != want {
				t.Errorf("%s 的出餐區不正確：%+v", name, p)
			}
		}
	})
	t.Run("一道一道上，全部上了才算上完一份", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "set_served_by_part", served(item, 1))
		apitest.Want[any](t, f.API, http.StatusNoContent, servedPart(item.Parts[0], 2))
		if got := f.item(t, visit); got.ServedQuantity != 0 || got.Parts[0].ServedQuantity != 2 {
			t.Errorf("只上了牛排，不算上完：%+v", got)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, servedPart(item.Parts[1], 1))
		apitest.Want[any](t, f.API, http.StatusNoContent, servedPart(item.Parts[2], 1))
		if got := f.item(t, visit); got.ServedQuantity != 1 || pendingOf() != 2 {
			t.Errorf("應該上完一份，還有 2 杯：%+v", got)
		}
	})
	t.Run("已經上了一道的那一份不能取消，退回之後才可以", func(t *testing.T) {
		got := f.item(t, visit)
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "quantity_exceeded", cancel(got, 1)) // 牛排兩份都上了
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "set_cancelled_whole", cancel(apigen.OrderItem{Id: got.Parts[1].Id, Version: got.Parts[1].Version}, 1))
		apitest.Want[any](t, f.API, http.StatusNoContent, servedPart(got.Parts[0], 1))
		apitest.WantError(t, f.API, http.StatusConflict, "order_changed", cancel(got, 1)) // 畫面還停在退回之前
		got = f.item(t, visit)
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "quantity_exceeded", cancel(got, 2))
		apitest.Want[any](t, f.API, http.StatusNoContent, cancel(got, 1))

		got = f.item(t, visit)
		for _, p := range got.Parts {
			if p.CancelledQuantity != 1 || p.ServedQuantity != 1 {
				t.Errorf("裡面的每一道都應該取消一份：%+v", p)
			}
		}
		if got.CancelledQuantity != 1 || pendingOf() != 0 || f.visit(t, visit).Charges.Total != 600 {
			t.Errorf("應該剩下一份、600 元，而且都上完了：%+v", got)
		}
		if orders := f.pending(t); len(orders) != 0 {
			t.Errorf("都上完了，不應該還在待出餐：%+v", orders)
		}
		atHot, atBar := f.take(t, hot), f.take(t, bar)
		if len(atHot) != 1 || !strings.Contains(atHot[0], "【取消】") || !strings.Contains(atHot[0], "1× 牛排") || len(atBar) != 1 || strings.Count(atBar[0], "1× 紅茶") != 2 {
			t.Errorf("兩個出餐區都要知道取消了：%q %q", atHot, atBar)
		}
	})
}

func TestSetMealAtTheSameTime(t *testing.T) {
	t.Run("兩個出餐區同時上菜，套餐的進度仍然正確", func(t *testing.T) {
		f := setupSet(t)
		visit, token := f.seat(t)
		item := f.placed(t, visit, token, 1)
		apitest.Want[any](t, f.API, http.StatusNoContent, servedPart(item.Parts[2], 1))
		codes := f.Together(t, "order_items", servedPart(item.Parts[0], 1), servedPart(item.Parts[1], 1))
		if !slices.Equal(codes, []int{http.StatusNoContent, http.StatusNoContent}) {
			t.Errorf("兩邊都應該成功：%v", codes)
		}
		if got := f.item(t, visit); got.ServedQuantity != 1 || len(f.pending(t)) != 0 {
			t.Errorf("全部上了，應該算上完：%+v", got)
		}
	})
	t.Run("上其中一道的同時取消整份，只有一邊成功", func(t *testing.T) {
		f := setupSet(t)
		visit, token := f.seat(t)
		item := f.placed(t, visit, token, 1)
		codes := f.Together(t, "order_items", servedPart(item.Parts[0], 1), cancel(item, 1))
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusNoContent, http.StatusConflict}) {
			t.Errorf("應該是一個成功、一個衝突：%v", codes)
		}
		got := f.item(t, visit)
		for _, p := range got.Parts {
			if p.CancelledQuantity != got.CancelledQuantity || p.ServedQuantity+p.CancelledQuantity > 1 {
				t.Errorf("套餐和裡面的餐點不一致：%+v", got)
			}
		}
	})
}
