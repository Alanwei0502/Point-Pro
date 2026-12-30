package bill_test

import (
	"net/http"
	"path"
	"testing"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

// 內用的服務費。情境見 https://github.com/Alanwei0502/Point-Pro/issues/138。

func setServiceCharge(percent int) apitest.Request {
	return apitest.Request{Method: "PUT", Path: main + "/service-charge", As: amy, Body: apigen.ServiceCharge{Percent: percent}}
}

// chargeTenPercent 讓門市加收一成服務費。
func (f fixture) chargeTenPercent(t *testing.T) {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusNoContent, setServiceCharge(10))
}

func (f fixture) visit(t *testing.T, path string) apigen.Visit {
	t.Helper()
	return apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: path, Operator: f.operator})
}

func TestServiceCharge(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.chargeTenPercent(t)
	visit := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(3)))

	t.Run("店員、顧客與座位圖看到的金額相同", func(t *testing.T) {
		v := f.visit(t, visit)
		if v.Subtotal != 180 || v.ServiceChargePercent != 10 || v.ServiceCharge != 18 || v.Total != 198 {
			t.Errorf("店員看到的金額不正確：%+v", v)
		}
		link := apitest.Want[apigen.OrderLink](t, f.API, http.StatusCreated, f.post(visit+"/order-link", nil)).Url
		g := apitest.Want[apigen.GuestVisit](t, f.API, http.StatusOK, guest("/visits/lookup", apigen.VisitToken{Token: path.Base(link)}))
		if g.Subtotal != 180 || g.ServiceChargePercent != 10 || g.ServiceCharge != 18 || g.Total != 198 {
			t.Errorf("顧客看到的金額不正確：%+v", g)
		}
		floor := apitest.Want[apigen.Floor](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/floor", Operator: f.operator})
		if len(floor.Visits) != 1 || floor.Visits[0].Total != 198 {
			t.Errorf("座位圖的金額不正確：%+v", floor.Visits)
		}
	})

	t.Run("結帳要包含服務費", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "total_changed", f.post(visit+"/checkout", cash(180)))
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(198)))
		if b := f.bills(t).Bills[0]; b.Total != 198 || b.ServiceCharge != 18 {
			t.Errorf("帳單不正確：%+v", b)
		}
	})

	t.Run("總覽列出營業額裡有多少服務費", func(t *testing.T) {
		if s := f.sales(t, 1); s.Total != 198 || s.ServiceCharge != 18 {
			t.Errorf("營業額不正確：%+v", s)
		}
	})
}

func TestServiceChargeSetWhileDining(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.chargeTenPercent(t)
	visit := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
	apitest.Want[any](t, f.API, http.StatusNoContent, setServiceCharge(0))

	t.Run("已經入座的客人照原本的費率，作廢後重新結帳也是", func(t *testing.T) {
		if v := f.visit(t, visit); v.Total != 66 {
			t.Errorf("金額不應該變：%+v", v)
		}
		bill := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(66))).Id
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(bill, "1", good))
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", card(66)))
	})

	t.Run("之後入座的照新的費率", func(t *testing.T) {
		next := f.seat(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(next+"/orders", f.order(1)))
		if v := f.visit(t, next); v.Total != 60 || v.ServiceChargePercent != 0 {
			t.Errorf("不應該再收服務費：%+v", v)
		}
	})
}

func TestServiceChargeNotOwed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.chargeTenPercent(t)

	t.Run("外帶不收", func(t *testing.T) {
		in := f.order(1)
		order := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(main+"/orders", apigen.TakeoutOrderInput{
			CustomerName: "林", RequestId: in.RequestId, Items: in.Items, ExpectedTotal: in.ExpectedTotal,
		})).Id
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(main+"/orders/"+order.String()+"/checkout", cash(60)))
	})

	t.Run("還沒點餐就離開，不用付服務費", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(f.seat(t)+"/end", nil))
	})

	t.Run("未付款離開的紀錄包含服務費", func(t *testing.T) {
		visit := f.seat(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/leave-unpaid", apigen.PinCredential{EmployeeNumber: "1", Pin: good}))
		if _, total := f.auditDetail(t, "visit_left_unpaid", "total"); total != "66" {
			t.Errorf("紀錄的金額不正確：%s", total)
		}
	})
}

// 顧客授權後、扣款結果還不明的時候改費率，帳單仍然是扣款當時的金額。
func TestServiceChargeByLinePay(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.chargeTenPercent(t)
	v := f.dine(t)
	apitest.WantError(t, f.API, http.StatusConflict, "total_changed", v.pay(60))
	token, id := f.start(t, v.pay(66))
	f.LinePay.Authorize(id)
	f.LinePay.LoseResponses(2)
	wantStatus(t, f.confirm(t, token), apigen.Confirming)
	apitest.Want[any](t, f.API, http.StatusNoContent, setServiceCharge(0))
	f.settle(t)
	if b := f.bills(t).Bills; len(b) != 1 || b[0].Total != 66 || b[0].ServiceCharge != 6 {
		t.Errorf("帳單不正確：%+v", b)
	}
}

func TestServiceChargeSettings(t *testing.T) {
	t.Parallel()
	f := setup(t)
	get := apitest.Request{Method: "GET", Path: main + "/service-charge", As: amy}
	if s := apitest.Want[apigen.ServiceCharge](t, f.API, http.StatusOK, get); s.Percent != 0 {
		t.Errorf("預設不收：%+v", s)
	}
	f.chargeTenPercent(t)
	if s := apitest.Want[apigen.ServiceCharge](t, f.API, http.StatusOK, get); s.Percent != 10 {
		t.Errorf("沒有存起來：%+v", s)
	}
	if _, percent := f.auditDetail(t, "service_charge_set", "percent"); percent != "10" {
		t.Errorf("操作紀錄不正確：%s", percent)
	}
	for _, percent := range []int{-1, 21} {
		apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", setServiceCharge(percent))
	}
	byStaff := setServiceCharge(0)
	byStaff.As, byStaff.Operator = "", f.operator
	apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", byStaff)
}
