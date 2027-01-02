package brand_test

import (
	"net/http"
	"testing"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
	"github.com/Alanwei0502/takotable/apps/api/internal/devidp"
)

const (
	amy = "amy@example.com" // sushi-go 的管理者
	ben = "ben@example.com" // 另一個品牌的管理者
	kim = "kim@example.com" // sushi-go 的店長，只被指派到 main
)

func createBrand(slug, location string) apigen.NewBrand {
	return apigen.NewBrand{
		Slug: slug, Name: slug, DisplayName: "Owner",
		Location: apigen.Location{Slug: location, Name: "總店"},
	}
}

func TestBrands(t *testing.T) {
	api := apitest.New(t)

	apitest.Want[any](t, api, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands", As: amy, Body: createBrand("sushi-go", "main")})
	// 門市代稱只要在品牌內唯一，不同品牌可以都有 main。
	apitest.Want[any](t, api, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands", As: ben, Body: createBrand("ben-shop", "main")})

	t.Run("開店後成為管理者，看得到第一家門市", func(t *testing.T) {
		brand := apitest.Want[apigen.Brand](t, api, http.StatusOK, apitest.Request{Method: "GET", Path: "/brands/sushi-go", As: amy})
		if brand.Role != "admin" || len(brand.Locations) != 1 || brand.Locations[0].Slug != "main" {
			t.Errorf("內容不正確：%+v", brand)
		}
		me := apitest.Want[apigen.Me](t, api, http.StatusOK, apitest.Request{Method: "GET", Path: "/me", As: amy})
		if len(me.Memberships) != 1 || me.Memberships[0].BrandSlug != "sushi-go" {
			t.Errorf("/me 只應該有自己的品牌：%+v", me.Memberships)
		}
	})

	t.Run("還沒有品牌的人", func(t *testing.T) {
		me := apitest.Want[apigen.Me](t, api, http.StatusOK, apitest.Request{Method: "GET", Path: "/me", As: "new@example.com"})
		if len(me.Memberships) != 0 {
			t.Errorf("應該沒有品牌：%+v", me.Memberships)
		}
	})

	t.Run("代稱重複或是保留字", func(t *testing.T) {
		apitest.WantError(t, api, http.StatusConflict, "slug_taken", apitest.Request{Method: "POST", Path: "/brands", As: ben, Body: createBrand("sushi-go", "main")})
		apitest.WantError(t, api, http.StatusUnprocessableEntity, "slug_reserved", apitest.Request{Method: "POST", Path: "/brands", As: ben, Body: createBrand("onboarding", "main")})
		apitest.WantError(t, api, http.StatusUnprocessableEntity, "slug_reserved", apitest.Request{Method: "POST", Path: "/brands", As: ben, Body: createBrand("takotable", "main")})
		apitest.WantError(t, api, http.StatusUnprocessableEntity, "slug_reserved", apitest.Request{Method: "POST", Path: "/brands", As: ben, Body: createBrand("ben-two", "members")})
		apitest.WantError(t, api, http.StatusUnprocessableEntity, "slug_reserved", apitest.Request{Method: "POST", Path: "/brands", As: ben, Body: createBrand("ben-two", "guest-data")})
		apitest.WantError(t, api, http.StatusUnprocessableEntity, "slug_reserved", apitest.Request{Method: "POST", Path: "/brands", As: ben, Body: createBrand("ben-two", "pay")})
		apitest.WantError(t, api, http.StatusUnprocessableEntity, "slug_reserved", apitest.Request{Method: "POST", Path: "/brands", As: ben, Body: createBrand("ben-two", "export")})
	})

	t.Run("別的品牌和不存在的品牌都回 404", func(t *testing.T) {
		for _, path := range []string{"/brands/ben-shop", "/brands/not-exist"} {
			apitest.WantError(t, api, http.StatusNotFound, "not_found", apitest.Request{Method: "GET", Path: path, As: amy})
		}
		apitest.WantError(t, api, http.StatusNotFound, "not_found", apitest.Request{
			Method: "POST", Path: "/brands/ben-shop/locations", As: amy, Body: apigen.Location{Slug: "sneaky", Name: "x"},
		})
	})

	t.Run("管理者新增與改名門市", func(t *testing.T) {
		api.Subscribe(t, "sushi-go", amy) // 免費方案只能有一家門市
		add := apitest.Request{Method: "POST", Path: "/brands/sushi-go/locations", As: amy, Body: apigen.Location{Slug: "taipei", Name: "台北店"}}
		apitest.Want[apigen.Location](t, api, http.StatusCreated, add)
		apitest.WantError(t, api, http.StatusConflict, "slug_taken", add)

		renamed := apitest.Want[apigen.Location](t, api, http.StatusOK, apitest.Request{
			Method: "PATCH", Path: "/brands/sushi-go/locations/taipei", As: amy, Body: apigen.LocationUpdate{Name: "台北車站店"},
		})
		if renamed.Name != "台北車站店" || renamed.Slug != "taipei" {
			t.Errorf("改名結果不正確：%+v", renamed)
		}
		apitest.WantError(t, api, http.StatusNotFound, "not_found", apitest.Request{
			Method: "PATCH", Path: "/brands/sushi-go/locations/nope", As: amy, Body: apigen.LocationUpdate{Name: "x"},
		})
	})

	t.Run("店長只看得到被指派的門市，也不能管理門市", func(t *testing.T) {
		_, err := api.DB.Admin.Exec(t.Context(), `
			WITH m AS (
				INSERT INTO members (brand_id, cognito_sub, role, display_name)
				SELECT id, $1, 'manager', 'Kim' FROM brands WHERE slug = 'sushi-go' RETURNING id, brand_id
			)
			INSERT INTO member_locations (brand_id, member_id, location_id)
			SELECT m.brand_id, m.id, l.id FROM m JOIN locations l ON l.brand_id = m.brand_id AND l.slug = 'main'`,
			devidp.User{Email: kim}.Subject())
		if err != nil {
			t.Fatal(err)
		}
		brand := apitest.Want[apigen.Brand](t, api, http.StatusOK, apitest.Request{Method: "GET", Path: "/brands/sushi-go", As: kim})
		if len(brand.Locations) != 1 || brand.Locations[0].Slug != "main" {
			t.Errorf("店長只應該看到 main：%+v", brand.Locations)
		}
		apitest.WantError(t, api, http.StatusForbidden, "forbidden", apitest.Request{
			Method: "POST", Path: "/brands/sushi-go/locations", As: kim, Body: apigen.Location{Slug: "kim-shop", Name: "x"},
		})
	})
}
