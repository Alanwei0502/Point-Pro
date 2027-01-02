package menu_test

import (
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

type logged struct {
	action string
	detail map[string]string
}

// menuLogs 依發生的順序列出品牌的操作紀錄。
func (f fixture) menuLogs(t *testing.T) []logged {
	t.Helper()
	rows := apitest.Want[[]apigen.AuditLog](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: brand + "/audit-logs", As: amy})
	out := make([]logged, len(rows))
	for i, r := range rows {
		if strings.HasPrefix(r.Action, "menu_") && r.Actor != "Owner" {
			t.Errorf("操作的人是 %q，應該是 Owner", r.Actor)
		}
		out[len(rows)-1-i] = logged{r.Action, r.Detail}
	}
	return out
}

func (f fixture) saveItem(t *testing.T, as string, id uuid.UUID, input apigen.MenuItemInput, status int) {
	t.Helper()
	apitest.Want[any](t, f.API, status, apitest.Request{Method: "PUT", Path: brand + "/menu/items/" + id.String(), As: as, Body: input})
}

// inputOf 是後台打開餐點、沒有修改就儲存時送出的內容。
func (f fixture) inputOf(t *testing.T, id uuid.UUID) apigen.MenuItemInput {
	t.Helper()
	for _, c := range f.menu(t).Categories {
		for _, i := range c.Items {
			if i.Id != id {
				continue
			}
			in := apigen.MenuItemInput{CategoryId: c.Id, Name: i.Name, Description: i.Description, Price: i.Price, ImageKey: i.ImageKey, OptionGroups: []apigen.MenuOptionGroupInput{}}
			for _, g := range i.OptionGroups {
				group := apigen.MenuOptionGroupInput{Id: &g.Id, Name: g.Name, MinSelect: g.MinSelect, MaxSelect: g.MaxSelect}
				for _, o := range g.Options {
					group.Options = append(group.Options, apigen.MenuOptionInput{Id: &o.Id, Name: o.Name, PriceDelta: o.PriceDelta})
				}
				in.OptionGroups = append(in.OptionGroups, group)
			}
			for _, g := range i.SetGroups {
				group := apigen.MenuSetGroupInput{Id: &g.Id, Name: g.Name, Count: g.Count}
				for _, c := range g.Choices {
					group.Choices = append(group.Choices, apigen.MenuSetChoiceInput{Id: &c.Id, ItemId: c.ItemId, PriceDelta: c.PriceDelta})
				}
				in.SetGroups = append(in.SetGroups, group)
			}
			return in
		}
	}
	t.Fatalf("菜單上沒有 %s", id)
	return apigen.MenuItemInput{}
}

func TestMenuChangesAreLogged(t *testing.T) {
	f := setup(t)
	food := f.category(t, "麵食")

	seen := len(f.menuLogs(t))
	// expect 確認從上一次檢查之後，剛好多了這幾筆。
	expect := func(t *testing.T, want ...logged) {
		t.Helper()
		all := f.menuLogs(t)
		got := all[seen:]
		seen = len(all)
		if len(got) != len(want) {
			t.Fatalf("多了 %+v，應該是 %+v", got, want)
		}
		for i := range want {
			if got[i].action != want[i].action || !maps.Equal(got[i].detail, want[i].detail) {
				t.Errorf("第 %d 筆是 %+v，應該是 %+v", i+1, got[i], want[i])
			}
		}
	}

	noodles := plain(food, "牛肉麵", 180)
	noodles.OptionGroups = []apigen.MenuOptionGroupInput{{
		Name: "加料", MaxSelect: 2, Options: []apigen.MenuOptionInput{{Name: "加蛋", PriceDelta: 10}, {Name: "加麵", PriceDelta: 20}},
	}}
	noodlesID := f.item(t, noodles)
	teaID := f.item(t, plain(food, "紅茶", 30))
	set := plain(food, "套餐", 220)
	set.SetGroups = []apigen.MenuSetGroupInput{{Name: "飲料", Count: 1, Choices: []apigen.MenuSetChoiceInput{{ItemId: teaID}}}}
	setID := f.item(t, set)

	t.Run("新增餐點", func(t *testing.T) {
		expect(t,
			logged{"menu_item_added", map[string]string{"item": "牛肉麵", "total": "180"}},
			logged{"menu_item_added", map[string]string{"item": "紅茶", "total": "30"}},
			logged{"menu_item_added", map[string]string{"item": "套餐", "total": "220"}})
	})

	t.Run("原封不動再存一次，或只改說明，不會留下紀錄", func(t *testing.T) {
		for _, id := range []uuid.UUID{noodlesID, setID} {
			f.saveItem(t, amy, id, f.inputOf(t, id), http.StatusNoContent)
		}
		in := f.inputOf(t, noodlesID)
		in.Description = "半筋半肉"
		f.saveItem(t, amy, noodlesID, in, http.StatusNoContent)
		expect(t)
	})

	t.Run("改價寫出原本與新的金額", func(t *testing.T) {
		in := f.inputOf(t, noodlesID)
		in.Price = 200
		f.saveItem(t, amy, noodlesID, in, http.StatusNoContent)
		expect(t, logged{"menu_item_price_changed", map[string]string{"item": "牛肉麵", "before": "180", "after": "200"}})
	})

	t.Run("同時改名、改價與選項的加價，各一筆，都用新的名稱", func(t *testing.T) {
		in := f.inputOf(t, noodlesID)
		in.Name, in.Price, in.OptionGroups[0].Options[0].PriceDelta = "紅燒牛肉麵", 210, 15
		f.saveItem(t, amy, noodlesID, in, http.StatusNoContent)
		expect(t,
			logged{"menu_item_renamed", map[string]string{"from": "牛肉麵", "to": "紅燒牛肉麵"}},
			logged{"menu_item_price_changed", map[string]string{"item": "紅燒牛肉麵", "before": "200", "after": "210"}},
			logged{"menu_option_price_changed", map[string]string{"item": "紅燒牛肉麵", "name": "加蛋", "before": "10", "after": "15"}})
	})

	t.Run("套餐裡的加價", func(t *testing.T) {
		in := f.inputOf(t, setID)
		in.SetGroups[0].Choices[0].PriceDelta = 10
		f.saveItem(t, amy, setID, in, http.StatusNoContent)
		expect(t, logged{"menu_option_price_changed", map[string]string{"item": "套餐", "name": "紅茶", "before": "0", "after": "10"}})
	})

	t.Run("兩位管理者同時改價，第二筆的原價是第一筆改完的價格", func(t *testing.T) {
		in := f.inputOf(t, setID)
		raise := func(price int) apitest.Request {
			in := in
			in.Price = price
			return apitest.Request{Method: "PUT", Path: brand + "/menu/items/" + setID.String(), As: amy, Body: in}
		}
		for _, status := range f.Together(t, "menu_items", raise(230), raise(240)) {
			if status != http.StatusNoContent {
				t.Errorf("回應 %d，應該是 204", status)
			}
		}
		all := f.menuLogs(t)
		got := all[seen:]
		seen = len(all)
		if len(got) != 2 || got[0].detail["before"] != "220" || got[1].detail["before"] != got[0].detail["after"] {
			t.Errorf("兩筆紀錄接不起來：%+v", got)
		}
	})

	t.Run("沒有成功的修改不留下紀錄", func(t *testing.T) {
		in := f.inputOf(t, noodlesID)
		in.Price, in.OptionGroups[0].MinSelect = 1, 9 // 價格先寫入，選項才被拒絕
		f.saveItem(t, amy, noodlesID, in, http.StatusUnprocessableEntity)
		nested := f.inputOf(t, teaID) // 寫入之後才檢查出套餐裡有套餐
		nested.Price, nested.SetGroups = 1, []apigen.MenuSetGroupInput{{Name: "飲料", Count: 1, Choices: []apigen.MenuSetChoiceInput{{ItemId: noodlesID}}}}
		f.saveItem(t, amy, teaID, nested, http.StatusUnprocessableEntity)
		in = f.inputOf(t, noodlesID)
		in.Price = 1
		f.saveItem(t, amy, uuid.New(), in, http.StatusNotFound)
		f.saveItem(t, kim, noodlesID, in, http.StatusForbidden)
		f.saveItem(t, ben, noodlesID, in, http.StatusNotFound)
		apitest.Want[any](t, f.API, http.StatusConflict, apitest.Request{Method: "DELETE", Path: brand + "/menu/items/" + teaID.String(), As: amy}) // 還在套餐裡
		expect(t)
	})

	t.Run("刪除餐點，寫出當時的價格", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: brand + "/menu/items/" + noodlesID.String(), As: amy})
		expect(t, logged{"menu_item_removed", map[string]string{"item": "紅燒牛肉麵", "total": "210"}})
	})

	t.Run("別的品牌看不到", func(t *testing.T) {
		for _, l := range apitest.Want[[]apigen.AuditLog](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/brands/ben-shop/audit-logs", As: ben}) {
			t.Errorf("不應該有紀錄：%+v", l)
		}
	})
}
