package menu_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

func TestSetMeals(t *testing.T) {
	f := setup(t)
	create := func(path string, body any) uuid.UUID {
		t.Helper()
		return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: brand + path, As: amy, Body: body}).Id
	}
	category := create("/menu/categories", apigen.CategoryInput{Name: "套餐測試"})
	item := func(name string) uuid.UUID { t.Helper(); return create("/menu/items", plain(category, name, 100)) }
	steak, tea, coffee := item("牛排"), item("紅茶"), item("咖啡")
	set := func(groups ...apigen.MenuSetGroupInput) apigen.MenuItemInput {
		in := plain(category, "商業午餐", 300)
		in.SetGroups = groups
		return in
	}
	group := func(name string, count int, items ...uuid.UUID) apigen.MenuSetGroupInput {
		g := apigen.MenuSetGroupInput{Name: name, Count: count}
		for _, i := range items {
			g.Choices = append(g.Choices, apigen.MenuSetChoiceInput{ItemId: i})
		}
		return g
	}
	put := func(id uuid.UUID, in apigen.MenuItemInput) apitest.Request {
		return apitest.Request{Method: "PUT", Path: brand + "/menu/items/" + id.String(), As: amy, Body: in}
	}
	id := create("/menu/items", set(group("主餐", 1, steak), group("飲料", 1, tea, coffee)))
	groups := func() []apigen.MenuSetGroup {
		t.Helper()
		for _, c := range f.menu(t).Categories {
			for _, i := range c.Items {
				if i.Id == id {
					return i.SetGroups
				}
			}
		}
		t.Fatal("找不到套餐")
		return nil
	}

	t.Run("修改之後沿用原有的 ID，顧客購物車裡的套餐才會繼續有效", func(t *testing.T) {
		before := groups()
		if len(before) != 2 || before[1].Name != "飲料" || len(before[1].Choices) != 2 || before[1].Choices[1].ItemId != coffee {
			t.Fatalf("套餐內容不正確：%+v", before)
		}
		drinks := apigen.MenuSetGroupInput{Id: &before[1].Id, Name: "飲料任選", Count: 1, Choices: []apigen.MenuSetChoiceInput{
			{Id: &before[1].Choices[1].Id, ItemId: coffee, PriceDelta: 20}, {ItemId: tea},
		}}
		apitest.Want[any](t, f.API, http.StatusNoContent, put(id, set(group("主餐", 1, steak), drinks)))
		after := groups()
		if after[1].Id != before[1].Id || after[1].Choices[0].Id != before[1].Choices[1].Id || after[1].Choices[0].PriceDelta != 20 || after[0].Id == before[0].Id {
			t.Errorf("應該沿用送來的 ID：%+v → %+v", before, after)
		}
	})

	withOptions := set(group("主餐", 1, steak))
	withOptions.OptionGroups = []apigen.MenuOptionGroupInput{{Name: "辣度", MinSelect: 0, MaxSelect: 1, Options: []apigen.MenuOptionInput{{Name: "小辣"}}}}
	for name, c := range map[string]struct {
		in   apigen.MenuItemInput
		code string
	}{
		"套餐裡有另一個套餐":   {set(group("主餐", 1, id)), "set_nested"},
		"同時有選項群組":     {withOptions, "set_with_options"},
		"同一組列了兩次":     {set(group("主餐", 1, steak, steak)), "set_choice_repeated"},
		"一份要選超過 20 道": {set(group("主餐", 10, steak), group("飲料", 10, tea), group("甜點", 1, coffee)), "set_too_many_picks"},
	} {
		t.Run(name, func(t *testing.T) {
			apitest.WantError(t, f.API, http.StatusUnprocessableEntity, c.code, apitest.Request{Method: "POST", Path: brand + "/menu/items", As: amy, Body: c.in})
		})
	}
	t.Run("套餐裡的餐點不能改成套餐", func(t *testing.T) {
		in := set(group("主餐", 1, coffee))
		in.Name = "牛排"
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "set_nested", put(steak, in))
	})
	t.Run("不存在或別的品牌的餐點", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "menu_changed", apitest.Request{Method: "POST", Path: brand + "/menu/items", As: amy, Body: set(group("主餐", 1, uuid.New()))})
	})
	t.Run("還在套餐裡的餐點不能刪除，說明是哪個套餐", func(t *testing.T) {
		got := apitest.Want[apigen.Error](t, f.API, http.StatusConflict, apitest.Request{Method: "DELETE", Path: brand + "/menu/items/" + steak.String(), As: amy})
		if got.Code != "item_in_set" || got.Subject == nil || *got.Subject != "商業午餐" {
			t.Errorf("應該說明是哪個套餐：%+v", got)
		}
	})

	t.Run("售完與不供應", func(t *testing.T) {
		choices := func() (sold bool, drinks []uuid.UUID) {
			t.Helper()
			menu := f.shopMenu(t, "main")
			for _, c := range menu.Categories {
				for _, i := range c.Items {
					if i.Id == id {
						for _, c := range i.SetGroups[1].Choices {
							drinks = append(drinks, c.ItemId)
						}
					}
				}
			}
			return slices.Contains(menu.SoldOutItemIds, id), drinks
		}
		availability := func(item uuid.UUID, a apigen.Availability) {
			t.Helper()
			apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
				Method: "PUT", Path: brand + "/locations/main/availability/" + item.String(), As: amy, Body: apigen.AvailabilityInput{Availability: a},
			})
		}
		availability(tea, apigen.SoldOut)
		if sold, drinks := choices(); sold || len(drinks) != 2 {
			t.Errorf("還有咖啡，套餐可以點：%v %v", sold, drinks)
		}
		availability(coffee, apigen.Hidden)
		if sold, drinks := choices(); !sold || !slices.Equal(drinks, []uuid.UUID{tea}) {
			t.Errorf("飲料都不能點，套餐應該售完，而且看不到不供應的咖啡：%v %v", sold, drinks)
		}
		availability(tea, apigen.Available)
		if sold, _ := choices(); sold {
			t.Error("恢復供應後應該可以點")
		}
	})

	t.Run("刪除套餐後，裡面的餐點就可以刪除", func(t *testing.T) {
		for _, i := range []uuid.UUID{id, steak} {
			apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: brand + "/menu/items/" + i.String(), As: amy})
		}
	})
}
