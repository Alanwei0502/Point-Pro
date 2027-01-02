package menu_test

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
	"github.com/Alanwei0502/takotable/apps/api/internal/devidp"
)

const (
	amy   = "amy@example.com" // sushi-go 的管理者
	kim   = "kim@example.com" // main 的店長
	ben   = "ben@example.com" // 另一個品牌的管理者
	brand = "/brands/sushi-go"
)

type fixture struct{ *apitest.API }

func setup(t *testing.T) fixture {
	t.Helper()
	f := fixture{apitest.New(t)}
	for owner, slug := range map[string]string{amy: "sushi-go", ben: "ben-shop"} {
		apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands", As: owner, Body: apigen.NewBrand{
			Slug: slug, Name: slug, DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"},
		}})
	}
	f.Subscribe(t, "sushi-go", amy) // 免費方案只能有一家門市
	apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: brand + "/locations", As: amy, Body: apigen.Location{Slug: "taipei", Name: "台北店"}})
	_, err := f.DB.Admin.Exec(t.Context(), `
		WITH m AS (INSERT INTO members (brand_id, cognito_sub, role, display_name)
		           SELECT id, $1, 'manager', 'Kim' FROM brands WHERE slug = 'sushi-go' RETURNING id, brand_id)
		INSERT INTO member_locations (brand_id, member_id, location_id)
		SELECT m.brand_id, m.id, l.id FROM m JOIN locations l ON l.brand_id = m.brand_id AND l.slug = 'main'`,
		devidp.User{Email: kim}.Subject())
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fixture) category(t *testing.T, name string) uuid.UUID {
	t.Helper()
	return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: brand + "/menu/categories", As: amy, Body: apigen.CategoryInput{Name: name},
	}).Id
}

func (f fixture) item(t *testing.T, input apigen.MenuItemInput) uuid.UUID {
	t.Helper()
	return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: brand + "/menu/items", As: amy, Body: input,
	}).Id
}

func (f fixture) menu(t *testing.T) apigen.Menu {
	t.Helper()
	return apitest.Want[apigen.Menu](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: brand + "/menu", As: kim})
}

func (f fixture) shopMenu(t *testing.T, location string) apigen.ShopMenu {
	t.Helper()
	return apitest.Want[apigen.ShopMenu](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/shops/sushi-go/locations/" + location + "/menu"})
}

func plain(category uuid.UUID, name string, price int) apigen.MenuItemInput {
	return apigen.MenuItemInput{CategoryId: category, Name: name, Price: price, OptionGroups: []apigen.MenuOptionGroupInput{}}
}

func names(c apigen.MenuCategory) []string {
	var out []string
	for _, i := range c.Items {
		out = append(out, i.Name)
	}
	return out
}

func categoryNames(categories []apigen.MenuCategory) []string {
	var out []string
	for _, c := range categories {
		out = append(out, c.Name)
	}
	return out
}

func TestMenuEditing(t *testing.T) {
	f := setup(t)
	sushi, drinks := f.category(t, "壽司"), f.category(t, "飲料")

	salmon := plain(sushi, "鮭魚", 60)
	salmon.OptionGroups = []apigen.MenuOptionGroupInput{{
		Name: "芥末", MinSelect: 1, MaxSelect: 1,
		Options: []apigen.MenuOptionInput{{Name: "要"}, {Name: "加量", PriceDelta: 5}},
	}}
	salmonID := f.item(t, salmon)
	tunaID := f.item(t, plain(sushi, "鮪魚", 80))
	f.item(t, plain(drinks, "綠茶", 30))

	t.Run("依新增順序排列，選項完整", func(t *testing.T) {
		m := f.menu(t)
		if len(m.Categories) != 2 || !slices.Equal(names(m.Categories[0]), []string{"鮭魚", "鮪魚"}) {
			t.Fatalf("菜單不正確：%+v", m)
		}
		g := m.Categories[0].Items[0].OptionGroups
		if len(g) != 1 || len(g[0].Options) != 2 || g[0].Options[1].PriceDelta != 5 {
			t.Errorf("選項不正確：%+v", g)
		}
	})

	t.Run("儲存時沿用原有選項的 ID，新增的產生新 ID", func(t *testing.T) {
		before := f.menu(t).Categories[0].Items[0].OptionGroups[0]
		foreign := uuid.New()
		updated := salmon
		updated.Price = 65
		updated.OptionGroups = []apigen.MenuOptionGroupInput{{
			Id: &before.Id, Name: "芥末", MinSelect: 0, MaxSelect: 1,
			Options: []apigen.MenuOptionInput{
				{Id: &before.Options[1].Id, Name: "加量", PriceDelta: 10},
				{Id: &before.Options[1].Id, Name: "重複的 ID"},
				{Id: &foreign, Name: "別人的 ID"},
			},
		}}
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: brand + "/menu/items/" + salmonID.String(), As: amy, Body: updated})
		item := f.menu(t).Categories[0].Items[0]
		after := item.OptionGroups[0]
		if item.Price != 65 || after.Id != before.Id || len(after.Options) != 3 || after.Options[0].Id != before.Options[1].Id || after.Options[0].PriceDelta != 10 {
			t.Errorf("儲存結果不正確：%+v", item)
		}
		if after.Options[1].Id == before.Options[1].Id || after.Options[2].Id == foreign {
			t.Error("不認識或重複的 ID 應該要換成新的")
		}
	})

	t.Run("調整順序", func(t *testing.T) {
		order := func(status int, category *uuid.UUID, ids ...uuid.UUID) {
			t.Helper()
			apitest.Want[any](t, f.API, status, apitest.Request{Method: "PUT", Path: brand + "/menu/order", As: amy, Body: apigen.MenuOrder{CategoryId: category, Ids: ids}})
		}
		order(http.StatusNoContent, nil, drinks, sushi)
		order(http.StatusNoContent, &sushi, tunaID, salmonID)
		order(http.StatusConflict, &drinks, tunaID) // 餐點不在這個分類。
		m := f.menu(t)
		if m.Categories[0].Name != "飲料" || !slices.Equal(names(m.Categories[1]), []string{"鮪魚", "鮭魚"}) {
			t.Errorf("順序不正確：%+v", m)
		}
	})

	t.Run("修改分類名稱，順序不變", func(t *testing.T) {
		before := f.menu(t).Categories
		rename := func(as, brand string, category uuid.UUID) apitest.Request {
			return apitest.Request{Method: "PUT", Path: brand + "/menu/categories/" + category.String(), As: as, Body: apigen.CategoryInput{Name: "茶飲"}}
		}
		apitest.WantError(t, f.API, http.StatusForbidden, "forbidden", rename(kim, brand, drinks))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", rename(ben, "/brands/ben-shop", drinks))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", rename(amy, brand, uuid.New()))
		if got := f.menu(t).Categories; !slices.Equal(categoryNames(got), categoryNames(before)) {
			t.Fatalf("被拒絕的修改不應該有影響：%v", categoryNames(got))
		}

		apitest.Want[any](t, f.API, http.StatusNoContent, rename(amy, brand, drinks))
		want := categoryNames(before)
		want[slices.Index(want, "飲料")] = "茶飲"
		if got := categoryNames(f.menu(t).Categories); !slices.Equal(got, want) {
			t.Errorf("預期 %v，實際 %v", want, got)
		}
	})

	t.Run("分類有餐點時不能刪除", func(t *testing.T) {
		del := apitest.Request{Method: "DELETE", Path: brand + "/menu/categories/" + drinks.String(), As: amy}
		apitest.WantError(t, f.API, http.StatusConflict, "category_not_empty", del)
		tea := f.menu(t).Categories[0].Items[0].Id
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: brand + "/menu/items/" + tea.String(), As: amy})
		apitest.Want[any](t, f.API, http.StatusNoContent, del)
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", del)
	})

	t.Run("不合理的內容", func(t *testing.T) {
		cases := map[string]struct {
			change func(*apigen.MenuItemInput)
			code   string
		}{
			"最少比最多還多": {func(i *apigen.MenuItemInput) { i.OptionGroups[0].MinSelect = 2 }, "option_group_range"},
			"選項不夠選":   {func(i *apigen.MenuItemInput) { i.OptionGroups[0].MaxSelect = 3 }, "option_group_range"},
			"不存在的分類":  {func(i *apigen.MenuItemInput) { i.CategoryId = uuid.New() }, "unknown_category"},
			"別的品牌的圖片": {func(i *apigen.MenuItemInput) {
				key := "brands/" + uuid.NewString() + "/menu/x.png"
				i.ImageKey = &key
			}, "invalid_image"},
		}
		for name, c := range cases {
			t.Run(name, func(t *testing.T) {
				input := salmon
				input.OptionGroups = slices.Clone(salmon.OptionGroups)
				c.change(&input)
				apitest.WantError(t, f.API, http.StatusUnprocessableEntity, c.code, apitest.Request{Method: "POST", Path: brand + "/menu/items", As: amy, Body: input})
			})
		}
	})

	t.Run("只有管理者可以修改", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusForbidden, "forbidden", apitest.Request{Method: "POST", Path: brand + "/menu/categories", As: kim, Body: apigen.CategoryInput{Name: "x"}})
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "GET", Path: brand + "/menu", As: ben})
		// 用自己品牌的網址帶別的品牌的餐點 ID：RLS 讓它查不到。
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "DELETE", Path: "/brands/ben-shop/menu/items/" + salmonID.String(), As: ben})
	})
}

func TestAvailabilityAndShopMenu(t *testing.T) {
	f := setup(t)
	sushi, drinks := f.category(t, "壽司"), f.category(t, "飲料")
	salmon, tuna := f.item(t, plain(sushi, "鮭魚", 60)), f.item(t, plain(sushi, "鮪魚", 80))
	tea := f.item(t, plain(drinks, "綠茶", 30))

	set := func(status int, as, location string, item uuid.UUID, a apigen.Availability) {
		t.Helper()
		apitest.Want[any](t, f.API, status, apitest.Request{
			Method: "PUT", Path: brand + "/locations/" + location + "/availability/" + item.String(), As: as, Body: apigen.AvailabilityInput{Availability: a},
		})
	}
	set(http.StatusNoContent, kim, "main", salmon, "sold_out")
	set(http.StatusNoContent, kim, "main", tuna, "hidden")
	set(http.StatusNoContent, kim, "main", tea, "sold_out")
	set(http.StatusNoContent, kim, "main", tea, "hidden") // 再改一次，覆蓋原本的狀態。
	set(http.StatusNotFound, kim, "taipei", salmon, "hidden")
	set(http.StatusNotFound, kim, "main", uuid.New(), "hidden")

	t.Run("顧客看不到不供應的餐點，售完的有標示", func(t *testing.T) {
		m := f.shopMenu(t, "main")
		if len(m.Categories) != 1 || !slices.Equal(names(m.Categories[0]), []string{"鮭魚"}) || !slices.Equal(m.SoldOutItemIds, []uuid.UUID{salmon}) {
			t.Errorf("菜單不正確：%+v", m)
		}
	})

	t.Run("各門市互不影響", func(t *testing.T) {
		if m := f.shopMenu(t, "taipei"); len(m.Categories) != 2 || len(m.SoldOutItemIds) != 0 {
			t.Errorf("台北店應該全部供應：%+v", m)
		}
	})

	t.Run("不存在的品牌與門市", func(t *testing.T) {
		for _, path := range []string{"/shops/nope", "/shops/nope/locations/main/menu", "/shops/sushi-go/locations/nope/menu"} {
			apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "GET", Path: path})
		}
		shop := apitest.Want[apigen.Shop](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/shops/ben-shop"})
		if len(shop.Locations) != 1 {
			t.Errorf("只應該有自己品牌的門市：%+v", shop)
		}
	})
}

func TestListAvailability(t *testing.T) {
	f := setup(t)
	sushi := f.category(t, "壽司")
	salmon, tuna := f.item(t, plain(sushi, "鮭魚", 60)), f.item(t, plain(sushi, "鮪魚", 80))
	f.item(t, plain(sushi, "玉子", 40)) // 從來沒有設定過，就是供應中

	set := func(item uuid.UUID, a apigen.Availability) {
		t.Helper()
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: brand + "/locations/main/availability/" + item.String(), As: kim, Body: apigen.AvailabilityInput{Availability: a},
		})
	}
	list := func(as, location string) apitest.Request {
		return apitest.Request{Method: "GET", Path: brand + "/locations/" + location + "/availability", As: as}
	}
	want := func(t *testing.T, r apitest.Request, expected map[uuid.UUID]apigen.Availability) {
		t.Helper()
		got := map[uuid.UUID]apigen.Availability{}
		for _, i := range apitest.Want[[]apigen.ItemAvailability](t, f.API, http.StatusOK, r) {
			got[i.ItemId] = i.Availability
		}
		if !maps.Equal(got, expected) {
			t.Errorf("預期 %v，實際 %v", expected, got)
		}
	}
	set(salmon, apigen.SoldOut)
	set(tuna, apigen.Hidden)

	t.Run("只列出不是供應中的餐點", func(t *testing.T) {
		want(t, list(kim, "main"), map[uuid.UUID]apigen.Availability{salmon: apigen.SoldOut, tuna: apigen.Hidden})
	})

	t.Run("其他門市不受影響，店長看不到沒有被指派的門市", func(t *testing.T) {
		want(t, list(amy, "taipei"), map[uuid.UUID]apigen.Availability{})
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", list(kim, "taipei"))
	})

	t.Run("恢復供應之後不再列出", func(t *testing.T) {
		set(salmon, apigen.Available)
		want(t, list(kim, "main"), map[uuid.UUID]apigen.Availability{tuna: apigen.Hidden})
	})
}

func TestUnusedImagesAreDeleted(t *testing.T) {
	f := setup(t)
	upload := func() *string {
		up := apitest.Want[apigen.ImageUpload](t, f.API, http.StatusOK, apitest.Request{
			Method: "POST", Path: brand + "/menu/images", As: amy, Body: map[string]any{"contentType": "image/png", "size": 10},
		})
		return &up.ImageKey
	}
	shared, next := upload(), upload()
	category := f.category(t, "壽司")
	salmon, tuna := plain(category, "鮭魚", 60), plain(category, "鮪魚", 60)
	salmon.ImageKey, tuna.ImageKey = shared, shared
	salmonID, tunaID := f.item(t, salmon), f.item(t, tuna)
	path := func(id uuid.UUID) string { return brand + "/menu/items/" + id.String() }
	want := func(when string, keys ...string) {
		t.Helper()
		if got := f.Images.Deleted(); !slices.Equal(got, keys) {
			t.Errorf("%s：預期刪除 %v，實際 %v", when, keys, got)
		}
	}

	salmon.ImageKey = next
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: path(salmonID), As: amy, Body: salmon})
	want("鮪魚還在用同一張")
	salmon.Price = 70
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: path(salmonID), As: amy, Body: salmon})
	want("沒有換圖片")
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: path(tunaID), As: amy})
	want("最後一道餐點刪除之後", *shared)
	salmon.ImageKey = nil
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: path(salmonID), As: amy, Body: salmon})
	want("移除圖片之後", *shared, *next)
}

func TestImageUpload(t *testing.T) {
	f := setup(t)
	upload := func(as string, contentType string, size int) apitest.Request {
		return apitest.Request{Method: "POST", Path: brand + "/menu/images", As: as, Body: map[string]any{"contentType": contentType, "size": size}}
	}
	got := apitest.Want[apigen.ImageUpload](t, f.API, http.StatusOK, upload(amy, "image/webp", 1000))
	if !strings.HasSuffix(got.ImageKey, ".webp") || got.ImageUrl != "http://images.test/"+got.ImageKey {
		t.Errorf("內容不正確：%+v", got)
	}

	item := plain(f.category(t, "壽司"), "鮭魚", 60)
	item.ImageKey = &got.ImageKey
	f.item(t, item)
	if url := f.shopMenu(t, "main").Categories[0].Items[0].ImageUrl; url == nil || *url != got.ImageUrl {
		t.Errorf("顧客菜單應該有圖片網址：%v", url)
	}

	apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", upload(amy, "image/svg+xml", 1000))
	apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", upload(amy, "image/png", 5<<20+1))
	apitest.WantError(t, f.API, http.StatusForbidden, "forbidden", upload(kim, "image/png", 1000))
}
