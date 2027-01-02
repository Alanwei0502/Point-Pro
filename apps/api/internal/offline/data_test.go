package offline_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

const (
	amy   = "amy@example.com"
	brand = "/brands/sushi-go"
	main  = brand + "/locations/main"
	good  = "274913"
)

// 牛肉麵 180 元、可以加辣（+10）；門市收一成服務費。
type fixture struct {
	*apitest.API
	a1, a2       uuid.UUID
	noodle, soup uuid.UUID
	spicy        uuid.UUID
	deviceID     uuid.UUID
	// device 是離線收銀機的憑證，operator 是店員小陳在另一台上的操作憑證。
	device, operator string
}

func (f fixture) as(method, path string, body any) apitest.Request {
	return apitest.Request{Method: method, Path: path, As: amy, Body: body}
}

func (f fixture) post(path string, body any) apitest.Request {
	return apitest.Request{Method: "POST", Path: path, Operator: f.operator, Body: body}
}

func setup(t *testing.T) fixture {
	t.Helper()
	f := fixture{API: apitest.New(t)}
	create := func(path string, body any) uuid.UUID {
		t.Helper()
		return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.as("POST", path, body)).Id
	}
	apitest.Want[any](t, f.API, http.StatusCreated, f.as("POST", "/brands", apigen.NewBrand{
		Slug: "sushi-go", Name: "壽司購", DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"},
	}))
	f.a1, f.a2 = f.AddTable(t, main, amy, "A1", 4), f.AddTable(t, main, amy, "A2", 2)
	category := create(brand+"/menu/categories", apigen.CategoryInput{Name: "主食"})
	f.noodle = create(brand+"/menu/items", apigen.MenuItemInput{CategoryId: category, Name: "牛肉麵", Price: 180, OptionGroups: []apigen.MenuOptionGroupInput{
		{Name: "辣度", MinSelect: 0, MaxSelect: 1, Options: []apigen.MenuOptionInput{{Name: "加辣", PriceDelta: 10}}},
	}})
	f.soup = create(brand+"/menu/items", apigen.MenuItemInput{CategoryId: category, Name: "貢丸湯", Price: 50, OptionGroups: []apigen.MenuOptionGroupInput{}})
	menu := apitest.Want[apigen.Menu](t, f.API, http.StatusOK, f.as("GET", brand+"/menu", nil))
	f.spicy = menu.Categories[0].Items[0].OptionGroups[0].Options[0].Id
	apitest.Want[any](t, f.API, http.StatusNoContent, f.as("PUT", main+"/service-charge", apigen.ServiceCharge{Percent: 10}))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.as("PUT", brand+"/pin", apigen.PinCredential{EmployeeNumber: "1", Pin: good}))
	create(main+"/staff", apigen.NewStaff{DisplayName: "小陳", EmployeeNumber: "101", Pin: good})

	f.device, f.deviceID = f.bind(t, "櫃台")
	apitest.Want[any](t, f.API, http.StatusNoContent, f.choose(&f.deviceID))
	other, _ := f.bind(t, "外場")
	f.operator = apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: "/device/operator", Device: other, Body: apigen.PinCredential{EmployeeNumber: "101", Pin: good},
	}).Token
	// 裝置早就綁定了：綁定之前的時間會當作平板的時鐘壞了。
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE devices SET created_at = now() - interval '60 days'"); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fixture) bind(t *testing.T, name string) (string, uuid.UUID) {
	t.Helper()
	tok := apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, f.as("POST", main+"/devices", apigen.DeviceInput{Name: name})).Token
	for _, d := range apitest.Want[[]apigen.Device](t, f.API, http.StatusOK, f.as("GET", main+"/devices", nil)) {
		if d.Name == name {
			return tok, d.Id
		}
	}
	t.Fatalf("找不到裝置 %s", name)
	return "", uuid.Nil
}

func (f fixture) choose(id *uuid.UUID) apitest.Request {
	return f.as("PUT", main+"/offline-register", apigen.OfflineRegisterInput{DeviceId: id})
}

func data(device string) apitest.Request {
	return apitest.Request{Method: "GET", Path: "/device/offline", Device: device}
}

func (f fixture) seat(t *testing.T, tables ...uuid.UUID) uuid.UUID {
	t.Helper()
	return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(main+"/visits", apigen.SeatInput{PartySize: 2, TableIds: tables})).Id
}

func visitPath(id uuid.UUID) string { return main + "/visits/" + id.String() }

func line(item uuid.UUID, quantity int, options ...uuid.UUID) apigen.OrderLineInput {
	return apigen.OrderLineInput{ItemId: item, Quantity: quantity, OptionIds: append([]uuid.UUID{}, options...)}
}

func (f fixture) order(t *testing.T, visit uuid.UUID, total int, lines ...apigen.OrderLineInput) uuid.UUID {
	t.Helper()
	return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(visitPath(visit)+"/orders",
		apigen.OrderInput{RequestId: uuid.New(), ExpectedTotal: total, Items: lines})).Id
}

// registers 是目前指定的裝置名稱。
func (f fixture) registers(t *testing.T) []string {
	t.Helper()
	names := []string{}
	for _, d := range apitest.Want[[]apigen.Device](t, f.API, http.StatusOK, f.as("GET", main+"/devices", nil)) {
		if d.OfflineRegister {
			names = append(names, d.Name)
		}
	}
	return names
}

func TestChooseOfflineRegister(t *testing.T) {
	f := setup(t)
	spare, spareID := f.bind(t, "備用")
	wantRegister := func(t *testing.T, names ...string) {
		t.Helper()
		got := f.registers(t)
		if len(got) != len(names) || len(names) == 1 && got[0] != names[0] {
			t.Errorf("離線收銀機是 %v，預期 %v", got, names)
		}
	}

	t.Run("只有指定的那一台拿得到資料，它自己也知道", func(t *testing.T) {
		wantRegister(t, "櫃台")
		apitest.Want[any](t, f.API, http.StatusOK, data(f.device))
		apitest.WantError(t, f.API, http.StatusConflict, "not_offline_register", data(spare))
		info := func(device string) bool {
			return apitest.Want[apigen.DeviceInfo](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/device", Device: device}).OfflineRegister
		}
		if !info(f.device) || info(spare) {
			t.Error("只有指定的那一台是離線收銀機")
		}
	})

	t.Run("改成別台時取代原本的，原本那一台就拿不到了", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.choose(&spareID))
		wantRegister(t, "備用")
		apitest.WantError(t, f.API, http.StatusConflict, "not_offline_register", data(f.device))
	})

	t.Run("兩個人同時指定不同的裝置，最後只有一台", func(t *testing.T) {
		for _, code := range f.Together(t, "locations", f.choose(&f.deviceID), f.choose(&spareID)) {
			if code != http.StatusNoContent {
				t.Errorf("兩邊都應該成功，收到 %d", code)
			}
		}
		if got := f.registers(t); len(got) != 1 {
			t.Errorf("應該只有一台：%v", got)
		}
	})

	t.Run("別家門市、不存在或撤銷的裝置不能指定，原本的不變", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.choose(&f.deviceID))
		f.Subscribe(t, "sushi-go", amy)
		apitest.Want[any](t, f.API, http.StatusCreated, f.as("POST", brand+"/locations", apigen.Location{Slug: "taipei", Name: "台北店"}))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found",
			f.as("PUT", brand+"/locations/taipei/offline-register", apigen.OfflineRegisterInput{DeviceId: &f.deviceID}))
		unknown := uuid.New()
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", f.choose(&unknown))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.as("DELETE", main+"/devices/"+spareID.String(), nil))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", f.choose(&spareID))
		wantRegister(t, "櫃台")
	})

	t.Run("店員在門市裝置上不能指定", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized",
			apitest.Request{Method: "PUT", Path: main + "/offline-register", Operator: f.operator, Body: apigen.OfflineRegisterInput{}})
	})

	t.Run("撤銷之後回到沒有指定，可以再指定別台", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.as("DELETE", main+"/devices/"+f.deviceID.String(), nil))
		wantRegister(t)
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", data(f.device))
		_, next := f.bind(t, "新的櫃台")
		apitest.Want[any](t, f.API, http.StatusNoContent, f.choose(&next))
		wantRegister(t, "新的櫃台")
	})

	t.Run("可以不使用，重複取消也成功，操作紀錄只在真的改變時留下", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.choose(nil))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.choose(nil))
		wantRegister(t)
		var unset int
		if err := f.DB.Admin.QueryRow(t.Context(), "SELECT count(*) FROM audit_logs WHERE action = 'offline_register_unset'").Scan(&unset); err != nil || unset != 1 {
			t.Errorf("取消應該剛好記錄一次：%d %v", unset, err)
		}
	})
}

func TestOfflineData(t *testing.T) {
	f := setup(t)
	visit := f.seat(t, f.a1)
	f.order(t, visit, 430, line(f.noodle, 2, f.spicy), line(f.soup, 1))
	get := func(t *testing.T) apigen.OfflineData {
		t.Helper()
		return apitest.Want[apigen.OfflineData](t, f.API, http.StatusOK, data(f.device))
	}

	t.Run("有菜單、桌位、每一桌點了什麼、服務費與操作的人", func(t *testing.T) {
		d := get(t)
		if age := time.Since(d.TakenAt); age < 0 || age > time.Minute {
			t.Errorf("資料的時間不正確：%v", d.TakenAt)
		}
		if d.TimeZone != "Asia/Taipei" || d.ServiceChargePercent != 10 || d.Menu.LocationName != "總店" || len(d.Menu.Categories[0].Items) != 2 {
			t.Errorf("門市的資料不正確：%+v", d)
		}
		if len(d.Operators) != 2 || d.Operators[0] != "Owner" || d.Operators[1] != "小陳" {
			t.Errorf("操作的人不正確：%v", d.Operators)
		}
		if len(d.Tables) != 2 || d.Tables[0].VisitId == nil || *d.Tables[0].VisitId != visit || d.Tables[1].VisitId != nil {
			t.Errorf("桌位不正確：%+v", d.Tables)
		}
		if len(d.Visits) != 1 {
			t.Fatalf("應該有一組客人：%+v", d.Visits)
		}
		v := d.Visits[0]
		if v.Id != visit || v.Paid || v.Split || v.Discount != nil || v.ServiceChargePercent != 10 || v.PartySize != 2 {
			t.Errorf("來客不正確：%+v", v)
		}
		if len(v.Items) != 2 || v.Items[0].UnitPrice != 190 || v.Items[0].Quantity != 2 || v.Items[0].Options[0].Name != "加辣" || v.Items[1].Name != "貢丸湯" {
			t.Errorf("點的餐不正確：%+v", v.Items)
		}
	})

	t.Run("改了服務費，已經入座的仍然照入座時的", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.as("PUT", main+"/service-charge", apigen.ServiceCharge{Percent: 0}))
		if d := get(t); d.ServiceChargePercent != 0 || d.Visits[0].ServiceChargePercent != 10 {
			t.Errorf("服務費不正確：門市 %d、來客 %d", d.ServiceChargePercent, d.Visits[0].ServiceChargePercent)
		}
	})

	t.Run("有套用的折扣、拆帳與付清的狀態", func(t *testing.T) {
		percent := 10
		discount := apitest.Want[apigen.Created](t, f.API, http.StatusCreated,
			f.as("POST", main+"/discounts", apigen.DiscountInput{Name: "常客", Percent: &percent})).Id
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: visitPath(visit) + "/discount", Operator: f.operator, Body: apigen.DiscountChoice{DiscountId: &discount},
		})
		if d := get(t).Visits[0].Discount; d == nil || d.Name != "常客" || d.Percent == nil || *d.Percent != 10 || d.Amount != nil {
			t.Errorf("折扣不正確：%+v", d)
		}
		// 430 − 43 + 39 = 426
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visitPath(visit)+"/checkout", apigen.CheckoutInput{ExpectedTotal: 426, Method: apigen.CheckoutInputMethodCash}))
		if v := get(t).Visits[0]; !v.Paid {
			t.Error("應該是已結帳")
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visitPath(visit)+"/end", nil))
		if d := get(t); len(d.Visits) != 0 || d.Tables[0].VisitId != nil {
			t.Errorf("離席之後不應該再出現：%+v", d.Visits)
		}
	})

	t.Run("還沒結帳的外帶也有，結帳或全部取消之後就沒有", func(t *testing.T) {
		takeout := func(name string) uuid.UUID {
			return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(main+"/orders", apigen.TakeoutOrderInput{
				CustomerName: name, RequestId: uuid.New(), ExpectedTotal: 50, Items: []apigen.OrderLineInput{line(f.soup, 1)},
			})).Id
		}
		paid, cancelled := takeout("林"), takeout("王")
		got := get(t).Takeouts
		if len(got) != 2 || got[0].Id != paid || got[0].CustomerName != "林" || got[0].Items[0].UnitPrice != 50 {
			t.Fatalf("外帶不正確：%+v", got)
		}
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(main+"/orders/"+paid.String()+"/checkout", apigen.CheckoutInput{ExpectedTotal: 50, Method: apigen.CheckoutInputMethodCash}))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(main+"/order-items/"+got[1].Items[0].Id.String()+"/cancel", apigen.CancelInput{Version: 1, Quantity: 1}))
		if got := get(t).Takeouts; len(got) != 0 {
			t.Errorf("結帳與取消的不應該再出現（%s、%s）：%+v", paid, cancelled, got)
		}
	})
}
