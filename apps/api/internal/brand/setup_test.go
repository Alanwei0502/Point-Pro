package brand_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

// 新門市開始營業前還缺什麼，見 docs/scenarios.md。
func TestSetupChecklist(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	const brand = "/brands/sushi-go"
	const main, taipei = brand + "/locations/main", brand + "/locations/taipei"
	as := func(method, path string, body any) apitest.Request {
		return apitest.Request{Method: method, Path: path, As: amy, Body: body}
	}
	ok := func(r apitest.Request) {
		t.Helper()
		apitest.Want[any](t, api, http.StatusNoContent, r)
	}
	create := func(path string, body any) uuid.UUID {
		t.Helper()
		return apitest.Want[apigen.Created](t, api, http.StatusCreated, as("POST", path, body)).Id
	}
	missing := func(location string, want ...apigen.SetupStep) {
		t.Helper()
		got := apitest.Want[apigen.SetupChecklist](t, api, http.StatusOK, as("GET", location+"/setup", nil)).Missing
		if !slices.Equal(got, want) {
			t.Errorf("%s 還缺的項目不正確：預期 %v，實際 %v", location, want, got)
		}
	}
	apitest.Want[any](t, api, http.StatusCreated, as("POST", "/brands", createBrand("sushi-go", "main")))

	// 剛建立的品牌，六項都還沒完成。照著清單一項一項做，做完就消失。
	missing(main, apigen.SetupStepMenu, apigen.SetupStepTables, apigen.SetupStepHours, apigen.SetupStepPin, apigen.SetupStepDevice, apigen.SetupStepCashFloat)

	category := create(brand+"/menu/categories", apigen.CategoryInput{Name: "壽司"})
	salmon := create(brand+"/menu/items", apigen.MenuItemInput{CategoryId: category, Name: "鮭魚", Price: 60, OptionGroups: []apigen.MenuOptionGroupInput{}})
	missing(main, apigen.SetupStepTables, apigen.SetupStepHours, apigen.SetupStepPin, apigen.SetupStepDevice, apigen.SetupStepCashFloat)

	api.AddTable(t, main, amy, "A1", 4)
	missing(main, apigen.SetupStepHours, apigen.SetupStepPin, apigen.SetupStepDevice, apigen.SetupStepCashFloat)

	rules := func(hours ...apigen.OpeningHours) apitest.Request {
		return as("PUT", main+"/booking-rules", apigen.BookingRulesInput{SlotMinutes: 30, DiningMinutes: 90, BookingDays: 30, Hours: append([]apigen.OpeningHours{}, hours...)})
	}
	ok(rules(apigen.OpeningHours{Weekday: 1, OpensAt: "11:00", ClosesAt: "21:00"}))
	missing(main, apigen.SetupStepPin, apigen.SetupStepDevice, apigen.SetupStepCashFloat)

	apitest.Want[any](t, api, http.StatusCreated, as("POST", main+"/staff", apigen.NewStaff{DisplayName: "小陳", EmployeeNumber: "101", Pin: "640719"}))
	missing(main, apigen.SetupStepDevice, apigen.SetupStepCashFloat)

	device := apitest.Want[apigen.DeviceCredential](t, api, http.StatusCreated, as("POST", main+"/devices", apigen.DeviceInput{Name: "櫃台"})).Token
	missing(main, apigen.SetupStepCashFloat)

	ok(as("PUT", main+"/cash-float", apigen.CashFloat{Amount: 2000}))
	missing(main)

	t.Run("售完或不供應的餐點不算，恢復後又完成", func(t *testing.T) {
		for _, a := range []apigen.Availability{"sold_out", "hidden"} {
			ok(as("PUT", main+"/availability/"+salmon.String(), apigen.AvailabilityInput{Availability: a}))
			missing(main, apigen.SetupStepAvailableItem)
		}
		ok(as("PUT", main+"/availability/"+salmon.String(), apigen.AvailabilityInput{Availability: "available"}))
		missing(main)
	})

	t.Run("設定好之後又拿掉，會再出現", func(t *testing.T) {
		ok(rules())
		missing(main, apigen.SetupStepHours)
		for _, d := range apitest.Want[[]apigen.Device](t, api, http.StatusOK, as("GET", main+"/devices", nil)) {
			ok(as("DELETE", main+"/devices/"+d.Id.String(), nil))
		}
		missing(main, apigen.SetupStepHours, apigen.SetupStepDevice)
	})

	t.Run("第二家門市各自計算；管理者的 PIN 每一家都能用", func(t *testing.T) {
		api.Subscribe(t, "sushi-go", amy)
		apitest.Want[any](t, api, http.StatusCreated, as("POST", brand+"/locations", apigen.Location{Slug: "taipei", Name: "台北店"}))
		missing(taipei, apigen.SetupStepTables, apigen.SetupStepHours, apigen.SetupStepPin, apigen.SetupStepDevice, apigen.SetupStepCashFloat)
		ok(as("PUT", brand+"/pin", apigen.PinCredential{EmployeeNumber: "1", Pin: "274913"}))
		missing(taipei, apigen.SetupStepTables, apigen.SetupStepHours, apigen.SetupStepDevice, apigen.SetupStepCashFloat)
		missing(main, apigen.SetupStepHours, apigen.SetupStepDevice)
	})

	t.Run("店員與別的品牌看不到", func(t *testing.T) {
		device = apitest.Want[apigen.DeviceCredential](t, api, http.StatusCreated, as("POST", main+"/devices", apigen.DeviceInput{Name: "廚房"})).Token
		operator := apitest.Want[apigen.DeviceCredential](t, api, http.StatusCreated, apitest.Request{
			Method: "POST", Path: "/device/operator", Device: device, Body: apigen.PinCredential{EmployeeNumber: "101", Pin: "640719"},
		}).Token
		apitest.WantError(t, api, http.StatusUnauthorized, "unauthorized", apitest.Request{Method: "GET", Path: main + "/setup", Operator: operator})
		apitest.WantError(t, api, http.StatusNotFound, "not_found", apitest.Request{Method: "GET", Path: main + "/setup", As: ben})
	})
}
