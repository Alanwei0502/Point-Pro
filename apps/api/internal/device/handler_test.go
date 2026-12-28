package device_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

const (
	amy   = "amy@example.com" // sushi-go 的管理者
	ben   = "ben@example.com" // 另一個品牌的管理者
	main  = "/brands/sushi-go/locations/main"
	other = "/brands/sushi-go/locations/taipei"
	good  = "274913"
	bad   = "000001"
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
	apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands/sushi-go/locations", As: amy, Body: apigen.Location{Slug: "taipei", Name: "台北店"}})
	return f
}

func (f fixture) bind(t *testing.T, location string) string {
	t.Helper()
	return apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: location + "/devices", As: amy, Body: apigen.DeviceInput{Name: "櫃台 iPad"},
	}).Token
}

func (f fixture) staff(t *testing.T, location, name, number string) uuid.UUID {
	t.Helper()
	return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: location + "/staff", As: amy, Body: apigen.NewStaff{DisplayName: name, EmployeeNumber: number, Pin: good},
	}).Id
}

func enter(device, number, pin string) apitest.Request {
	return apitest.Request{Method: "POST", Path: "/device/operator", Device: device, Body: apigen.PinCredential{EmployeeNumber: number, Pin: pin}}
}

func (f fixture) operate(t *testing.T, device, number string) string {
	t.Helper()
	return apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, enter(device, number, good)).Token
}

func TestOperatorSession(t *testing.T) {
	f := setup(t)
	device := f.bind(t, main)
	staffID := f.staff(t, main, "小陳", "101")
	reservations := func(operator, location string) apitest.Request {
		return apitest.Request{Method: "GET", Path: location + "/reservations", Operator: operator}
	}

	info := apitest.Want[apigen.DeviceInfo](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/device", Device: device})
	if info.Brand.Slug != "sushi-go" || info.Location.Slug != "main" {
		t.Errorf("裝置資料不正確：%+v", info)
	}

	operator := f.operate(t, device, "101")
	me := apitest.Want[apigen.Operator](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/device/operator", Operator: operator})
	if me.DisplayName != "小陳" || me.Role != apigen.RoleStaff {
		t.Errorf("操作的人不正確：%+v", me)
	}

	t.Run("店員能做門市的日常操作，不能進後台功能", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusOK, reservations(operator, main))
		for _, path := range []string{main + "/staff", main + "/devices", main + "/booking-rules", "/brands/sushi-go/members", "/me"} {
			apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", apitest.Request{Method: "GET", Path: path, Operator: operator})
		}
	})

	t.Run("裝置憑證本身不能操作", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", apitest.Request{Method: "GET", Path: main + "/reservations", Device: device})
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", apitest.Request{Method: "GET", Path: "/device/operator", Operator: device})
	})

	t.Run("管理者在裝置上也只能操作裝置所在的門市", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: "/brands/sushi-go/pin", As: amy, Body: apigen.PinCredential{EmployeeNumber: "1", Pin: good},
		})
		admin := f.operate(t, f.bind(t, main), "1")
		apitest.Want[any](t, f.API, http.StatusOK, reservations(admin, main))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", reservations(admin, other))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", reservations(admin, "/brands/ben-shop/locations/main"))
	})

	t.Run("換人之後前一位的憑證失效", func(t *testing.T) {
		f.staff(t, main, "小林", "102")
		next := f.operate(t, device, "102")
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", reservations(operator, main))
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: "/device/operator", Operator: next})
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", reservations(next, main))
	})

	t.Run("過期、移除店員、撤銷裝置都會立刻失效", func(t *testing.T) {
		operator := f.operate(t, device, "101")
		if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE devices SET operator_expires_at = now() - interval '1 second'"); err != nil {
			t.Fatal(err)
		}
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", reservations(operator, main))

		operator = f.operate(t, device, "101")
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: main + "/staff/" + staffID.String(), As: amy})
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", reservations(operator, main))

		operator = f.operate(t, device, "102")
		for _, d := range apitest.Want[[]apigen.Device](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/devices", As: amy}) {
			apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: main + "/devices/" + d.Id.String(), As: amy})
		}
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", reservations(operator, main))
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", enter(device, "102", good))
	})
}

func TestPINLockout(t *testing.T) {
	f := setup(t)
	device := f.bind(t, main)
	id := f.staff(t, main, "小陳", "101")
	f.staff(t, other, "小張", "201")

	wrong := func(r apitest.Request) {
		t.Helper()
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "pin_incorrect", r)
	}
	wrong(enter(device, "999", good)) // 沒有這個編號
	wrong(enter(device, "201", good)) // 別家門市的店員

	for range 4 {
		wrong(enter(device, "101", bad))
	}
	f.operate(t, device, "101") // 成功之後重新計算
	for range 5 {
		wrong(enter(device, "101", bad))
	}
	apitest.WantError(t, f.API, http.StatusConflict, "pin_locked", enter(device, "101", good))

	t.Run("時間到了可以再試", func(t *testing.T) {
		if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE members SET pin_locked_until = now() - interval '1 second' WHERE pin_locked_until IS NOT NULL"); err != nil {
			t.Fatal(err)
		}
		f.operate(t, device, "101")
	})

	t.Run("店長重設 PIN 會解除鎖定", func(t *testing.T) {
		for range 5 {
			wrong(enter(device, "101", bad))
		}
		next := "385024"
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: main + "/staff/" + id.String(), As: amy, Body: apigen.StaffInput{DisplayName: "小陳", EmployeeNumber: "101", Pin: &next},
		})
		wrong(enter(device, "101", good))
		apitest.Want[any](t, f.API, http.StatusCreated, enter(device, "101", next))
	})
}

func TestStaffManagement(t *testing.T) {
	f := setup(t)
	id := f.staff(t, main, "小陳", "101")
	input := func(number, pin string) apigen.NewStaff {
		return apigen.NewStaff{DisplayName: "x", EmployeeNumber: number, Pin: pin}
	}

	apitest.WantError(t, f.API, http.StatusConflict, "employee_number_taken", apitest.Request{Method: "POST", Path: other + "/staff", As: amy, Body: input("101", good)})
	apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "pin_too_simple", apitest.Request{Method: "POST", Path: main + "/staff", As: amy, Body: input("102", "123456")})
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "GET", Path: main + "/staff", As: ben})
	// 要從店員所在的門市管理。
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "DELETE", Path: other + "/staff/" + id.String(), As: amy})

	list := apitest.Want[[]apigen.Staff](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/staff", As: amy})
	if len(list) != 1 || list[0].EmployeeNumber != "101" {
		t.Errorf("店員列表不正確：%+v", list)
	}
}
