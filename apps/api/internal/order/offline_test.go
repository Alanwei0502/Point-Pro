package order_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 店裡對外斷網時，客人的手機用行動網路仍然送得出訂單，廚房卻看不到。

func (f fixture) bindDevice(t *testing.T) (device string) {
	t.Helper()
	return apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, post(main+"/devices", apigen.DeviceInput{Name: "櫃台"})).Token
}

func (f fixture) report(t *testing.T, device string, watching bool) {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
		Method: "PUT", Path: "/device/presence", Device: device, Body: apigen.ReportPresenceJSONBody{Watching: watching},
	})
}

// silence 讓目前所有的回報都變成 seconds 秒之前的事。
func (f fixture) silence(t *testing.T, seconds int) {
	t.Helper()
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE devices SET reported_at = reported_at - make_interval(secs => $1)", seconds); err != nil {
		t.Fatal(err)
	}
}

func TestGuestOrderWhileOffline(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, token := f.seat(t)
	accepted := func(t *testing.T) {
		t.Helper()
		apitest.Want[any](t, f.API, http.StatusCreated, f.guestOrder(token, uuid.New(), 1, 60))
	}
	refused := func(t *testing.T) {
		t.Helper()
		apitest.WantError(t, f.API, http.StatusConflict, "location_offline", f.guestOrder(token, uuid.New(), 1, 60))
	}

	t.Run("還沒有裝置回報過的門市可以點餐", accepted)
	counter := f.bindDevice(t)
	t.Run("綁定之後還沒打開畫面也可以", accepted)

	f.report(t, counter, true)
	t.Run("裝置剛剛回報過，可以點餐", accepted)
	f.silence(t, 50)
	t.Run("只漏掉一兩次，仍然可以點餐", accepted)

	t.Run("超過 60 秒沒有訊號就擋下，恢復後用同一個購物車再送，只成立一張", func(t *testing.T) {
		f.silence(t, 11)
		cart, before := f.guestOrder(token, uuid.New(), 2, 120), len(f.visit(t, visit).Orders)
		apitest.WantError(t, f.API, http.StatusConflict, "location_offline", cart)
		f.report(t, counter, true)
		first := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, cart).Id
		f.silence(t, 61)
		// 已經成立，只是客人沒收到回應：要告訴他已經點好了。
		if again := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, cart).Id; again != first {
			t.Errorf("應該回傳原本的訂單 %s，實際 %s", first, again)
		}
		if n := len(f.visit(t, visit).Orders); n != before+1 {
			t.Errorf("應該只多一張訂單：%d → %d", before, n)
		}
	})

	t.Run("離線時店員用別的網路仍然可以代點", func(t *testing.T) {
		refused(t)
		apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/orders", apigen.OrderInput{RequestId: uuid.New(), Items: f.lines(1), ExpectedTotal: 60}))
	})

	kitchen := f.bindDevice(t)
	t.Run("還有一台在回報，就不算離線", func(t *testing.T) {
		f.report(t, kitchen, true)
		accepted(t)
	})
	t.Run("沒有訊號的是已經撤銷的裝置，不算離線", func(t *testing.T) {
		f.silence(t, 61)
		refused(t)
		for _, d := range apitest.Want[[]apigen.Device](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/devices", As: amy}) {
			apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: main + "/devices/" + d.Id.String(), As: amy})
		}
		accepted(t)
	})

	tablet := f.bindDevice(t)
	t.Run("平板休眠或關閉頁面不算離線", func(t *testing.T) {
		f.report(t, tablet, true)
		f.report(t, tablet, false)
		f.silence(t, 3600)
		accepted(t)
	})
}

func TestReportPresenceRefused(t *testing.T) {
	t.Parallel()
	f := setup(t)
	for name, device := range map[string]string{"沒有憑證": "", "憑證不正確": "nope"} {
		t.Run(name, func(t *testing.T) {
			apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", apitest.Request{
				Method: "PUT", Path: "/device/presence", Device: device, Body: apigen.ReportPresenceJSONBody{Watching: true},
			})
		})
	}
}
