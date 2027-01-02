package bill_test

import (
	"net/http"
	"path"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 結帳套用折扣。情境見 https://github.com/Alanwei0502/takotable/issues/140。

func newDiscount(in apigen.DiscountInput) apitest.Request {
	return apitest.Request{Method: "POST", Path: main + "/discounts", As: amy, Body: in}
}

func removeDiscount(id uuid.UUID) apitest.Request {
	return apitest.Request{Method: "DELETE", Path: main + "/discounts/" + id.String(), As: amy}
}

func (f fixture) percentOff(t *testing.T, name string, percent int) uuid.UUID {
	t.Helper()
	return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, newDiscount(apigen.DiscountInput{Name: name, Percent: &percent})).Id
}

func (f fixture) amountOff(t *testing.T, name string, amount int) uuid.UUID {
	t.Helper()
	return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, newDiscount(apigen.DiscountInput{Name: name, Amount: &amount})).Id
}

// apply 替來客或外帶訂單（subject 是 API 路徑）套用折扣，id 是 nil 就是取消。
func (f fixture) apply(subject string, id *uuid.UUID) apitest.Request {
	return apitest.Request{Method: "PUT", Path: subject + "/discount", Operator: f.operator, Body: apigen.DiscountChoice{DiscountId: id}}
}

func (f fixture) takeout(t *testing.T, quantity int) string {
	t.Helper()
	in := f.order(quantity)
	return main + "/orders/" + apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(main+"/orders", apigen.TakeoutOrderInput{
		CustomerName: "林", RequestId: in.RequestId, Items: in.Items, ExpectedTotal: in.ExpectedTotal,
	})).Id.String()
}

func wantCharges(t *testing.T, c apigen.Charges, name string, off, service, total int) {
	t.Helper()
	applied := apigen.AppliedDiscount{}
	if c.Discount != nil {
		applied = *c.Discount
	}
	if applied.Name != name || applied.Amount != off || c.ServiceCharge != service || c.Total != total {
		t.Errorf("預期折扣「%s」%d、服務費 %d、合計 %d，收到 %+v（折扣 %+v）", name, off, service, total, c, applied)
	}
}

func TestDiscount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.chargeTenPercent(t)
	tenOff, hundredOff := f.percentOff(t, "九折", 10), f.amountOff(t, "生日禮", 100)
	visit := f.seat(t)
	qr := path.Base(apitest.Want[apigen.OrderLink](t, f.API, http.StatusCreated, f.post(visit+"/order-link", nil)).Url)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(3)))

	t.Run("服務費用折扣後的金額計算，顧客也看得到", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(visit, &tenOff))
		wantCharges(t, f.visit(t, visit).Charges, "九折", 18, 16, 178)
		wantCharges(t, apitest.Want[apigen.GuestVisit](t, f.API, http.StatusOK, guest("/visits/lookup", apigen.VisitToken{Token: qr})).Charges, "九折", 18, 16, 178)
		if floor := apitest.Want[apigen.Floor](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/floor", Operator: f.operator}); floor.Visits[0].Total != 178 {
			t.Errorf("座位圖的金額不正確：%+v", floor.Visits)
		}
	})

	t.Run("可以換成另一個，也可以取消", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(visit, &hundredOff))
		wantCharges(t, f.visit(t, visit).Charges, "生日禮", 100, 8, 88)
		apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(visit, nil))
		wantCharges(t, f.visit(t, visit).Charges, "", 0, 18, 198)
	})

	t.Run("套用之後又加點，用新的小計計算", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(visit, &tenOff))
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
		wantCharges(t, f.visit(t, visit).Charges, "九折", 24, 22, 238)
	})

	t.Run("刪除折扣不影響已經套用的客人，之後不能再選", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, removeDiscount(tenOff))
		wantCharges(t, f.visit(t, visit).Charges, "九折", 24, 22, 238)
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", f.apply(visit, &tenOff))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", removeDiscount(tenOff))
	})

	t.Run("帳單寫出折扣，總覽列出總共折了多少", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "total_changed", f.post(visit+"/checkout", cash(264)))
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(238)))
		b := f.bills(t).Bills[0]
		if b.Total != 238 || b.ServiceCharge != 22 || b.Discount == nil || *b.Discount != (apigen.AppliedDiscount{Name: "九折", Amount: 24}) {
			t.Errorf("帳單不正確：%+v", b)
		}
		if s := f.sales(t, 1); s.Total != 238 || s.Discount != 24 || s.ServiceCharge != 22 {
			t.Errorf("營業額不正確：%+v", s)
		}
		apitest.WantError(t, f.API, http.StatusConflict, "already_paid", f.apply(visit, &hundredOff))
	})
}

func TestDiscountOnTakeout(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.chargeTenPercent(t)
	tenOff := f.percentOff(t, "九折", 10)
	order := f.takeout(t, 2)
	apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(order, &tenOff))

	pending := apitest.Want[apigen.PendingOrders](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/orders", Operator: f.operator}).Orders
	if len(pending) != 1 || pending[0].Charges == nil {
		t.Fatalf("外帶訂單要有應付金額：%+v", pending)
	}
	wantCharges(t, *pending[0].Charges, "九折", 12, 0, 108)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(order+"/checkout", cash(108)))
	if b := f.bills(t).Bills[0]; b.Total != 108 || b.Discount == nil || b.Discount.Amount != 12 {
		t.Errorf("帳單不正確：%+v", b)
	}
}

// 折到 0 元也要結帳，才查得到折了多少。
func TestDiscountToZero(t *testing.T) {
	t.Parallel()
	f := setup(t)
	treat := f.amountOff(t, "招待", 1000)
	apitest.Want[any](t, f.API, http.StatusNoContent, f.setLinePay("2000000001", "secret"))

	visit := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(visit, &treat))
	if v := f.visit(t, visit); !v.CanCheckout || v.Charges.Total != 0 {
		t.Errorf("0 元也要結帳：%+v", v)
	}
	apitest.WantError(t, f.API, http.StatusConflict, "visit_unpaid", f.post(visit+"/end", nil))
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(0)))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))

	order := f.takeout(t, 1)
	apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(order, &treat))
	apitest.WantError(t, f.API, http.StatusConflict, "nothing_to_pay", f.post(order+"/line-pay", apigen.ExpectedTotalInput{ExpectedTotal: 0}))
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(order+"/checkout", cash(0)))
	if s := f.sales(t, 1); s.Total != 0 || s.BillCount != 2 || s.Discount != 120 {
		t.Errorf("營業額不正確：%+v", s)
	}
}

func TestDiscountDuringLinePay(t *testing.T) {
	t.Parallel()
	f := setup(t)
	tenOff := f.percentOff(t, "九折", 10)
	v := f.dine(t)

	t.Run("顧客還沒看到折扣就付款，不會用舊的金額扣款", func(t *testing.T) {
		token, id := f.start(t, v.pay(60))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(v.visit, &tenOff))
		f.LinePay.Authorize(id)
		wantStatus(t, f.confirm(t, token), apigen.Failed)
	})

	t.Run("正在扣款時不能改折扣，帳單照扣款的金額", func(t *testing.T) {
		token, id := f.start(t, v.pay(54))
		f.LinePay.Authorize(id)
		f.LinePay.LoseResponses(2)
		wantStatus(t, f.confirm(t, token), apigen.Confirming)
		apitest.WantError(t, f.API, http.StatusConflict, "payment_in_progress", f.apply(v.visit, nil))
		f.settle(t)
		if b := f.bills(t).Bills; len(b) != 1 || b[0].Total != 54 || b[0].Discount == nil || b[0].Discount.Amount != 6 {
			t.Errorf("帳單不正確：%+v", b)
		}
	})
}

func TestDiscountSettings(t *testing.T) {
	t.Parallel()
	f := setup(t)
	list := func(location string) []apigen.Discount {
		return apitest.Want[[]apigen.Discount](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: location + "/discounts", As: amy})
	}
	tenOff := f.percentOff(t, "九折", 10)
	f.amountOff(t, "生日禮", 100)
	got := list(main)
	if len(got) != 2 || got[0].Id != tenOff || got[0].Name != "九折" || *got[0].Percent != 10 || got[0].Amount != nil || *got[1].Amount != 100 {
		t.Errorf("折扣不正確：%+v", got)
	}

	t.Run("不能套用別家門市的折扣", func(t *testing.T) {
		f.Subscribe(t, "sushi-go", amy)
		apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands/sushi-go/locations", As: amy, Body: apigen.Location{Slug: "second", Name: "二店"}})
		if other := list("/brands/sushi-go/locations/second"); len(other) != 0 {
			t.Errorf("折扣只屬於一家門市：%+v", other)
		}
		zero := 5
		elsewhere := newDiscount(apigen.DiscountInput{Name: "二店限定", Amount: &zero})
		elsewhere.Path = "/brands/sushi-go/locations/second/discounts"
		id := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, elsewhere).Id
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", f.apply(f.seat(t), &id))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", removeDiscount(id))
	})

	t.Run("內容不正確", func(t *testing.T) {
		n := func(v int) *int { return &v }
		for _, in := range []apigen.DiscountInput{
			{Name: "零折", Percent: n(0)}, {Name: "全免", Percent: n(100)}, {Name: "折零元", Amount: n(0)},
			{Name: "  ", Percent: n(10)},
		} {
			apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", newDiscount(in))
		}
		for _, in := range []apigen.DiscountInput{{Name: "都沒填"}, {Name: "都填了", Percent: n(10), Amount: n(10)}} {
			apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "discount_kind", newDiscount(in))
		}
	})

	t.Run("店員只能選用，不能新增或刪除", func(t *testing.T) {
		percent := 50
		create, remove := newDiscount(apigen.DiscountInput{Name: "五折", Percent: &percent}), removeDiscount(tenOff)
		for _, r := range []apitest.Request{create, remove} {
			r.As, r.Operator = "", f.operator
			apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", r)
		}
		apitest.Want[[]apigen.Discount](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/discounts", Operator: f.operator})
	})

	t.Run("留下操作紀錄", func(t *testing.T) {
		order := f.takeout(t, 1)
		apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(order, &tenOff))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(order, nil))
		apitest.Want[any](t, f.API, http.StatusNoContent, removeDiscount(tenOff))
		if n := f.auditCount(t, "discount_added"); n != 3 {
			t.Errorf("新增的紀錄應該有 3 筆：%d", n)
		}
		if who, name := f.auditDetail(t, "discount_applied", "name"); who != "小陳" || name != "九折" {
			t.Errorf("套用的紀錄不正確：%s %s", who, name)
		}
		for _, action := range []string{"discount_cancelled", "discount_removed"} {
			if n := f.auditCount(t, action); n != 1 {
				t.Errorf("%s 應該有 1 筆：%d", action, n)
			}
		}
	})
}
