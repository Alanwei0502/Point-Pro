package bill_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

const (
	amy  = "amy@example.com"
	main = "/brands/sushi-go/locations/main"
	good = "274913"
)

type fixture struct {
	*apitest.API
	table, salmon uuid.UUID
	// operator 是店員小陳（101）在門市裝置上的操作憑證；店長 Owner 的編號是 1。
	operator string
}

func setup(t *testing.T) fixture {
	t.Helper()
	f := fixture{API: apitest.New(t)}
	as := func(method, path string, body any) apitest.Request {
		return apitest.Request{Method: method, Path: path, As: amy, Body: body}
	}
	create := func(path string, body any) uuid.UUID {
		t.Helper()
		return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, as("POST", path, body)).Id
	}
	apitest.Want[any](t, f.API, http.StatusCreated, as("POST", "/brands", apigen.NewBrand{
		Slug: "sushi-go", Name: "壽司購", DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"},
	}))
	f.table = f.AddTable(t, main, amy, "A1", 4)
	category := create("/brands/sushi-go/menu/categories", apigen.CategoryInput{Name: "壽司"})
	f.salmon = create("/brands/sushi-go/menu/items", apigen.MenuItemInput{CategoryId: category, Name: "鮭魚", Price: 60, OptionGroups: []apigen.MenuOptionGroupInput{}})

	apitest.Want[any](t, f.API, http.StatusNoContent, as("PUT", "/brands/sushi-go/pin", apigen.PinCredential{EmployeeNumber: "1", Pin: good}))
	create(main+"/staff", apigen.NewStaff{DisplayName: "小陳", EmployeeNumber: "101", Pin: good})
	device := apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, as("POST", main+"/devices", apigen.DeviceInput{Name: "櫃台"})).Token
	f.operator = apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: "/device/operator", Device: device, Body: apigen.PinCredential{EmployeeNumber: "101", Pin: good},
	}).Token
	return f
}

func (f fixture) post(path string, body any) apitest.Request {
	return apitest.Request{Method: "POST", Path: path, Operator: f.operator, Body: body}
}

func (f fixture) order(quantity int) apigen.OrderInput {
	return apigen.OrderInput{RequestId: uuid.New(), ExpectedTotal: 60 * quantity, Items: []apigen.OrderLineInput{
		{ItemId: f.salmon, Quantity: quantity, OptionIds: []uuid.UUID{}},
	}}
}

func (f fixture) seat(t *testing.T) string {
	t.Helper()
	return main + "/visits/" + apitest.Want[apigen.Created](t, f.API, http.StatusCreated,
		f.post(main+"/visits", apigen.SeatInput{PartySize: 2, TableIds: []uuid.UUID{f.table}})).Id.String()
}

func (f fixture) bills(t *testing.T) apigen.BillDay {
	t.Helper()
	return apitest.Want[apigen.BillDay](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/bills", Operator: f.operator})
}

func (f fixture) auditDetail(t *testing.T, action, key string) (actor, value string) {
	t.Helper()
	if err := f.DB.Admin.QueryRow(t.Context(),
		"SELECT actor_name, detail->>$2 FROM audit_logs WHERE action = $1", action, key).Scan(&actor, &value); err != nil {
		t.Fatal(err)
	}
	return actor, value
}

func cash(total int) apigen.CheckoutInput {
	return apigen.CheckoutInput{ExpectedTotal: total, Method: apigen.CheckoutInputMethodCash}
}

func card(total int) apigen.CheckoutInput {
	return apigen.CheckoutInput{ExpectedTotal: total, Method: apigen.CheckoutInputMethodCard}
}

func TestCheckoutVisit(t *testing.T) {
	f := setup(t)
	visit := f.seat(t)
	apitest.WantError(t, f.API, http.StatusConflict, "nothing_to_pay", f.post(visit+"/checkout", cash(0)))

	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(2)))
	// 畫面上還是第一張訂單的金額：顧客剛剛又加點了。
	apitest.WantError(t, f.API, http.StatusConflict, "total_changed", f.post(visit+"/checkout", cash(60)))
	bill := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(180))).Id
	apitest.WantError(t, f.API, http.StatusConflict, "already_paid", f.post(visit+"/checkout", cash(180)))

	v := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: visit, Operator: f.operator})
	item := v.Orders[0].Items[0]
	cancel := f.post(main+"/order-items/"+item.Id.String()+"/cancel", apigen.CancelInput{Version: item.Version, Quantity: 1})

	t.Run("結帳後不能再點餐或取消，但可以繼續上菜", func(t *testing.T) {
		if !v.Paid {
			t.Error("應該顯示已結帳")
		}
		apitest.WantError(t, f.API, http.StatusConflict, "already_paid", f.post(visit+"/orders", f.order(1)))
		apitest.WantError(t, f.API, http.StatusConflict, "already_paid", cancel)
		served := v.Orders[1].Items[0]
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: main + "/order-items/" + served.Id.String() + "/served", Operator: f.operator,
			Body: apigen.ServedInput{Version: served.Version, ServedQuantity: 2},
		})
	})

	t.Run("作廢帳單需要店長核准，之後可以修改並重新結帳", func(t *testing.T) {
		void := func(number, pin string) apitest.Request {
			return f.post(main+"/bills/"+bill.String()+"/void", apigen.PinCredential{EmployeeNumber: number, Pin: pin})
		}
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "approver_not_manager", void("101", good))
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "pin_incorrect", void("1", "000001"))
		if day := f.bills(t); day.Total != 180 || day.Bills[0].VoidedAt != nil {
			t.Fatalf("沒有核准就不能作廢：%+v", day)
		}
		var failures int
		if err := f.DB.Admin.QueryRow(t.Context(), "SELECT pin_failures FROM members WHERE employee_number = '1'").Scan(&failures); err != nil || failures != 1 {
			t.Errorf("PIN 錯誤次數要留下來：%d %v", failures, err)
		}

		apitest.Want[any](t, f.API, http.StatusNoContent, void("1", good))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", void("1", good))
		if actor, approver := f.auditDetail(t, "bill_voided", "approver"); actor != "小陳" || approver != "Owner" {
			t.Errorf("應該記下操作者與核准者：%s、%s", actor, approver)
		}

		apitest.Want[any](t, f.API, http.StatusNoContent, cancel)
		apitest.WantError(t, f.API, http.StatusConflict, "visit_unpaid", f.post(visit+"/end", nil))
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(120)))
		if day := f.bills(t); day.Total != 120 || len(day.Bills) != 2 || *day.Bills[0].Cashier != "小陳" {
			t.Errorf("實收金額不含作廢的帳單：%+v", day)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))
	})
}

// 刷卡只留下紀錄，規則和現金相同；作廢時由店員自己在刷卡機上退刷，系統沒有要等的退款。
func TestCheckoutByCard(t *testing.T) {
	f := setup(t)
	visit := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(2)))

	// LINE Pay 帳單只能由付款流程建立，不能由店員宣告已付清。
	apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request",
		f.post(visit+"/checkout", apigen.CheckoutInput{ExpectedTotal: 120, Method: "line_pay"}))
	apitest.WantError(t, f.API, http.StatusConflict, "total_changed", f.post(visit+"/checkout", card(60)))
	id := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(visit+"/checkout", card(120))).Id
	apitest.WantError(t, f.API, http.StatusConflict, "already_paid", f.post(visit+"/checkout", cash(120)))
	if day := f.bills(t); day.Total != 120 || day.Bills[0].Method != apigen.PaymentMethodCard || *day.Bills[0].Cashier != "小陳" {
		t.Errorf("應該有一張信用卡帳單：%+v", day)
	}

	apitest.Want[any](t, f.API, http.StatusNoContent,
		f.post(main+"/bills/"+id.String()+"/void", apigen.PinCredential{EmployeeNumber: "1", Pin: good}))
	if day := f.bills(t); day.Total != 0 || day.Bills[0].VoidedAt == nil || day.Bills[0].Refunding {
		t.Errorf("作廢後不計入實收，也沒有處理中的退款：%+v", day)
	}
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(120)))
}

func TestLeaveUnpaid(t *testing.T) {
	f := setup(t)
	visit := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))

	leave := func(number string) apitest.Request {
		return f.post(visit+"/leave-unpaid", apigen.PinCredential{EmployeeNumber: number, Pin: good})
	}
	apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "approver_not_manager", leave("101"))
	apitest.WantError(t, f.API, http.StatusConflict, "visit_unpaid", f.post(visit+"/end", nil))
	apitest.Want[any](t, f.API, http.StatusNoContent, leave("1"))
	if actor, total := f.auditDetail(t, "visit_left_unpaid", "total"); actor != "小陳" || total != "60" {
		t.Errorf("操作紀錄不正確：%s、%s", actor, total)
	}
	apitest.WantError(t, f.API, http.StatusConflict, "visit_ended", f.post(visit+"/checkout", cash(60)))
	f.seat(t) // 桌位已經釋出
}

func TestCheckoutTakeout(t *testing.T) {
	f := setup(t)
	in := f.order(2)
	id := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(main+"/orders", apigen.TakeoutOrderInput{
		CustomerName: "林", RequestId: in.RequestId, Items: in.Items, ExpectedTotal: in.ExpectedTotal,
	})).Id
	pending := func() []apigen.Order {
		return apitest.Want[apigen.PendingOrders](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/orders", Operator: f.operator}).Orders
	}

	item := pending()[0].Items[0]
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
		Method: "PUT", Path: main + "/order-items/" + item.Id.String() + "/served", Operator: f.operator,
		Body: apigen.ServedInput{Version: item.Version, ServedQuantity: 2},
	})
	if orders := pending(); len(orders) != 1 || orders[0].Paid {
		t.Fatalf("餐點給了但還沒付錢，要留在清單上：%+v", orders)
	}

	apitest.Want[any](t, f.API, http.StatusCreated, f.post(main+"/orders/"+id.String()+"/checkout", cash(120)))
	if orders := pending(); len(orders) != 0 {
		t.Errorf("付清而且給完就離開清單：%+v", orders)
	}
	if b := f.bills(t).Bills[0]; b.CustomerName == nil || *b.CustomerName != "林" || b.OrderNumber == nil || *b.OrderNumber != 1 {
		t.Errorf("帳單要看得出是哪一張外帶訂單：%+v", b)
	}

	// 內用的訂單不能單獨結帳。
	visit := f.seat(t)
	dineIn := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1))).Id
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", f.post(main+"/orders/"+dineIn.String()+"/checkout", cash(60)))
}

// 打烊對帳時才發現付款方式記錯，這時客人早就離席了。
func TestVoidAfterLeaving(t *testing.T) {
	f := setup(t)
	void := func(bill uuid.UUID) apitest.Request {
		return f.post(main+"/bills/"+bill.String()+"/void", apigen.PinCredential{EmployeeNumber: "1", Pin: good})
	}
	visit := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(2)))
	bill := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(120))).Id
	apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))
	apitest.WantError(t, f.API, http.StatusConflict, "visit_ended", f.post(visit+"/checkout", card(120)))

	apitest.Want[any](t, f.API, http.StatusNoContent, void(bill))
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", card(120)))
	if day := f.bills(t); day.Total != 120 || day.Bills[0].Method != apigen.PaymentMethodCard {
		t.Errorf("實收應該改記成信用卡：%+v", day)
	}
	f.seat(t) // 重新結帳不會把桌子要回來
}
