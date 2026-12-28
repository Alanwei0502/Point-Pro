package brand_test

import (
	"net/http"
	"path"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

func TestSuspendBrand(t *testing.T) {
	api := apitest.New(t)
	const owner, other, operator = "owner@example.com", "other@example.com", "ops@example.com"
	as := func(who, method, target string, body any) apitest.Request {
		return apitest.Request{Method: method, Path: target, As: who, Body: body, PlatformAdmin: who == operator}
	}
	for who, slug := range map[string]string{owner: "sushi-go", other: "ramen-go"} {
		apitest.Want[any](t, api, http.StatusCreated, as(who, "POST", "/brands", apigen.NewBrand{
			Slug: slug, Name: slug, DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"},
		}))
	}
	category := apitest.Want[apigen.Created](t, api, http.StatusCreated, as(owner, "POST", "/brands/sushi-go/menu/categories", apigen.CategoryInput{Name: "壽司"})).Id
	table := apitest.Want[apigen.Created](t, api, http.StatusCreated, as(owner, "POST", "/brands/sushi-go/locations/main/tables", apigen.TableInput{Name: "A1", Capacity: 4})).Id
	visit := apitest.Want[apigen.Created](t, api, http.StatusCreated, as(owner, "POST", "/brands/sushi-go/locations/main/visits", apigen.SeatInput{TableIds: []uuid.UUID{table}, PartySize: 2})).Id
	link := apitest.Want[apigen.OrderLink](t, api, http.StatusCreated, as(owner, "POST", "/brands/sushi-go/locations/main/visits/"+visit.String()+"/order-link", nil)).Url
	device := apitest.Want[apigen.DeviceCredential](t, api, http.StatusCreated, as(owner, "POST", "/brands/sushi-go/locations/main/devices", apigen.DeviceInput{Name: "iPad"})).Token
	set := func(who, slug string, suspended bool) apitest.Request {
		return as(who, "PUT", "/platform/brands/"+slug+"/suspension", apigen.SuspensionInput{Suspended: suspended})
	}

	// 品牌的管理者不是平台管理者。
	apitest.WantError(t, api, http.StatusForbidden, "forbidden", as(owner, "GET", "/platform/brands", nil))
	apitest.WantError(t, api, http.StatusForbidden, "forbidden", set(owner, "sushi-go", true))
	apitest.WantError(t, api, http.StatusNotFound, "not_found", set(operator, "nobody", true))
	// 平台管理者不能進入品牌。
	apitest.WantError(t, api, http.StatusNotFound, "not_found", as(operator, "GET", "/brands/sushi-go", nil))
	if me := apitest.Want[apigen.Me](t, api, http.StatusOK, as(operator, "GET", "/me", nil)); !me.PlatformAdmin {
		t.Error("平台管理者的 platformAdmin 應該是 true")
	}

	for range 2 { // 重複停用沒有影響
		apitest.Want[any](t, api, http.StatusNoContent, set(operator, "sushi-go", true))
	}
	brands := apitest.Want[[]apigen.PlatformBrand](t, api, http.StatusOK, as(operator, "GET", "/platform/brands", nil))
	if len(brands) != 2 {
		t.Fatalf("應該看到 2 個品牌，收到 %+v", brands)
	}
	for _, b := range brands {
		if b.Suspended != (b.Slug == "sushi-go") || b.LocationCount != 1 {
			t.Errorf("品牌的狀態不正確：%+v", b)
		}
	}

	// 後台唯讀。
	if b := apitest.Want[apigen.Brand](t, api, http.StatusOK, as(owner, "GET", "/brands/sushi-go", nil)); !b.Suspended {
		t.Error("後台應該看得到品牌已停用")
	}
	apitest.Want[any](t, api, http.StatusOK, as(owner, "GET", "/brands/sushi-go/locations/main/orders", nil))
	newItem := as(owner, "POST", "/brands/sushi-go/menu/items", apigen.MenuItemInput{CategoryId: category, Name: "鮭魚", Price: 60, OptionGroups: []apigen.MenuOptionGroupInput{}})
	for _, r := range []apitest.Request{
		newItem,
		as(owner, "POST", "/brands/sushi-go/locations", apigen.Location{Slug: "taipei", Name: "台北店"}),
		as(owner, "PUT", "/brands/sushi-go/pin", apigen.PinCredential{EmployeeNumber: "1", Pin: "284719"}),
	} {
		apitest.WantError(t, api, http.StatusForbidden, "brand_suspended", r)
	}
	// 門市裝置看得到停用。
	if d := apitest.Want[apigen.DeviceInfo](t, api, http.StatusOK, apitest.Request{Method: "GET", Path: "/device", Device: device}); !d.Suspended {
		t.Error("裝置應該看得到品牌已停用")
	}
	// 顧客頁暫停，別的品牌不受影響。
	apitest.WantError(t, api, http.StatusForbidden, "brand_suspended", apitest.Request{Method: "GET", Path: "/shops/sushi-go"})
	apitest.WantError(t, api, http.StatusForbidden, "brand_suspended", apitest.Request{Method: "POST", Path: "/visits/lookup", Body: apigen.VisitToken{Token: path.Base(link)}})
	apitest.Want[any](t, api, http.StatusOK, apitest.Request{Method: "GET", Path: "/shops/ramen-go"})
	api.Subscribe(t, "ramen-go", other)
	apitest.Want[any](t, api, http.StatusCreated, as(other, "POST", "/brands/ramen-go/locations", apigen.Location{Slug: "taipei", Name: "台北店"}))

	// 重新啟用後恢復正常，稽核紀錄看得到停用與啟用各一次。
	apitest.Want[any](t, api, http.StatusNoContent, set(operator, "sushi-go", false))
	apitest.Want[any](t, api, http.StatusCreated, newItem)
	apitest.Want[any](t, api, http.StatusOK, apitest.Request{Method: "GET", Path: "/shops/sushi-go"})
	var actions []string
	for _, l := range apitest.Want[[]apigen.AuditLog](t, api, http.StatusOK, as(owner, "GET", "/brands/sushi-go/audit-logs", nil)) {
		if l.Actor == "Point Pro" {
			actions = append(actions, l.Action)
		}
	}
	if len(actions) != 2 || actions[0] != "brand_resumed" || actions[1] != "brand_suspended" {
		t.Errorf("稽核紀錄不正確：%v", actions)
	}
}
