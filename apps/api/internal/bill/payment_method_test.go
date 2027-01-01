package bill_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

// 店家自訂的付款方式。情境見 https://github.com/Alanwei0502/takotable/issues/194。

func newPaymentMethod(location, name string) apitest.Request {
	return apitest.Request{Method: "POST", Path: location + "/payment-methods", As: amy, Body: apigen.CustomPaymentMethodInput{Name: name}}
}

func removePaymentMethod(id uuid.UUID) apitest.Request {
	return apitest.Request{Method: "DELETE", Path: main + "/payment-methods/" + id.String(), As: amy}
}

func (f fixture) paymentMethod(t *testing.T, name string) uuid.UUID {
	t.Helper()
	return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, newPaymentMethod(main, name)).Id
}

func (f fixture) paymentMethods(t *testing.T, location string) []apigen.CustomPaymentMethod {
	t.Helper()
	return apitest.Want[[]apigen.CustomPaymentMethod](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: location + "/payment-methods", As: amy})
}

func custom(total int, id uuid.UUID) apigen.CheckoutInput {
	return apigen.CheckoutInput{ExpectedTotal: total, Method: apigen.CheckoutInputMethodOther, CustomMethodId: &id}
}

func wantMethod(t *testing.T, b apigen.Bill, name string) {
	t.Helper()
	if b.Method != apigen.PaymentMethodOther || b.MethodName == nil || *b.MethodName != name {
		t.Errorf("付款方式應該是「%s」：%+v", name, b)
	}
}

func TestCustomPaymentMethod(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.setCashFloat(t, 2000)
	jkopay := f.paymentMethod(t, "街口支付")
	transfer := f.paymentMethod(t, "轉帳")

	t.Run("帳單與營業額寫出名稱，和其他付款方式分開列", func(t *testing.T) {
		f.dineAndPay(t, 1, cash(60))
		f.dineAndPay(t, 1, card(60))
		f.dineAndPay(t, 2, custom(120, transfer))
		f.dineAndPay(t, 3, custom(180, jkopay))
		f.dineAndPay(t, 1, custom(60, jkopay))
		wantMethod(t, f.bills(t).Bills[0], "街口支付")

		s := f.sales(t, 1)
		got, sum := map[string]int{}, 0
		for _, m := range s.Methods {
			name := string(m.Method)
			if m.MethodName != nil {
				name = *m.MethodName
			}
			got[name] = m.Total
			sum += m.Total
		}
		if want := (map[string]int{"cash": 60, "card": 60, "轉帳": 120, "街口支付": 240}); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("預期 %v，收到 %v", want, got)
		}
		if sum != s.Total || s.Total != 480 || s.BillCount != 5 {
			t.Errorf("加起來應該等於實收：%d，%+v", sum, s)
		}
	})

	t.Run("不算進現金清點", func(t *testing.T) {
		wantCount(t, f.count(t, 2060, false), 2000, 60, 0, 2000)
	})

	t.Run("外帶也可以用，作廢之後可以改收現金", func(t *testing.T) {
		order := f.takeout(t, 1)
		bill := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(order+"/checkout", custom(60, jkopay))).Id
		wantMethod(t, f.bills(t).Bills[0], "街口支付")
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(bill, "1", good))
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(order+"/checkout", cash(60)))
	})

	t.Run("移除之後以前的帳單不變，不能再選", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, removePaymentMethod(jkopay))
		kept := 0
		for _, b := range f.bills(t).Bills {
			if b.MethodName != nil && *b.MethodName == "街口支付" {
				kept++
			}
		}
		if kept != 3 {
			t.Errorf("以前的 3 張帳單要保留名稱：%d", kept)
		}
		order := f.takeout(t, 1)
		apitest.WantError(t, f.API, http.StatusConflict, "payment_method_not_found", f.post(order+"/checkout", custom(60, jkopay)))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", removePaymentMethod(jkopay))
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(order+"/checkout", cash(60))) // 沒有成功的那次沒有留下帳單
	})

	t.Run("沒有說是哪一個就不能結帳", func(t *testing.T) {
		in := custom(60, transfer)
		in.CustomMethodId = nil
		apitest.WantError(t, f.API, http.StatusConflict, "payment_method_not_found", f.post(f.takeout(t, 1)+"/checkout", in))
	})
}

func TestPaymentMethodSettings(t *testing.T) {
	t.Parallel()
	f := setup(t)
	if got := f.paymentMethods(t, main); len(got) != 0 {
		t.Errorf("一開始沒有自訂的付款方式：%+v", got)
	}
	jkopay := f.paymentMethod(t, "街口支付")

	t.Run("同一家門市不能重複，移除之後可以再加", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "payment_method_taken", newPaymentMethod(main, "街口支付"))
		apitest.Want[any](t, f.API, http.StatusNoContent, removePaymentMethod(jkopay))
		f.paymentMethod(t, "街口支付")
		if got := f.paymentMethods(t, main); len(got) != 1 || got[0].Name != "街口支付" || got[0].Id == jkopay {
			t.Errorf("應該只有新的那一個：%+v", got)
		}
	})

	t.Run("名稱不能空白", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", newPaymentMethod(main, "  "))
	})

	t.Run("同時新增同一個名稱，只有一個成功", func(t *testing.T) {
		codes := f.Together(t, "locations", newPaymentMethod(main, "禮券"), newPaymentMethod(main, "禮券"))
		if len(f.paymentMethods(t, main)) != 2 {
			t.Errorf("應該只多一個：%v", codes)
		}
	})

	t.Run("最多 10 個", func(t *testing.T) {
		for i := len(f.paymentMethods(t, main)); i < 10; i++ {
			f.paymentMethod(t, fmt.Sprintf("方式 %d", i))
		}
		apitest.WantError(t, f.API, http.StatusConflict, "too_many_payment_methods", newPaymentMethod(main, "第 11 個"))
	})

	t.Run("別家門市看不到，也不能用", func(t *testing.T) {
		second := "/brands/sushi-go/locations/second"
		f.Subscribe(t, "sushi-go", amy)
		apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands/sushi-go/locations", As: amy, Body: apigen.Location{Slug: "second", Name: "二店"}})
		if got := f.paymentMethods(t, second); len(got) != 0 {
			t.Errorf("付款方式只屬於一家門市：%+v", got)
		}
		id := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, newPaymentMethod(second, "二店限定")).Id
		apitest.WantError(t, f.API, http.StatusConflict, "payment_method_not_found", f.post(f.takeout(t, 1)+"/checkout", custom(60, id)))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", removePaymentMethod(id))
	})

	t.Run("店員只能選用，不能新增或刪除", func(t *testing.T) {
		for _, r := range []apitest.Request{newPaymentMethod(main, "私下收"), removePaymentMethod(f.paymentMethods(t, main)[0].Id)} {
			r.As, r.Operator = "", f.operator
			apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", r)
		}
		apitest.Want[[]apigen.CustomPaymentMethod](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/payment-methods", Operator: f.operator})
	})

	t.Run("留下操作紀錄", func(t *testing.T) {
		if n := f.auditCount(t, "payment_method_added"); n != 12 {
			t.Errorf("新增的紀錄應該有 12 筆：%d", n)
		}
		if who, name := f.auditDetail(t, "payment_method_removed", "name"); who != "Owner" || name != "街口支付" {
			t.Errorf("刪除的紀錄不正確：%s %s", who, name)
		}
	})
}
