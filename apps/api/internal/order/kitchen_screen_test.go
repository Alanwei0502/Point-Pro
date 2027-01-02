package order_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

// 廚房的平板斷線或被關掉時，只有它自己知道；客人仍然可以點餐，廚房卻看不到。

const (
	onKitchen = apigen.PresenceKitchen
	onOther   = apigen.PresenceOther
	onPIN     = apigen.ReportPresenceJSONBodyScreen("") // 輸入 PIN 的畫面不說明在看哪一頁
)

func (f fixture) bindNamed(t *testing.T, name string) (device string) {
	t.Helper()
	return apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, post(main+"/devices", apigen.DeviceInput{Name: name})).Token
}

func (f fixture) looksAt(t *testing.T, device string, screen apigen.ReportPresenceJSONBodyScreen, watching bool) {
	t.Helper()
	body := apigen.ReportPresenceJSONBody{Watching: watching}
	if screen != onPIN {
		body.Screen = &screen
	}
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: "/device/presence", Device: device, Body: body})
}

// kitchenAged 讓廚房的畫面都變成 seconds 秒之前看的。
func (f fixture) kitchenAged(t *testing.T, seconds int) {
	t.Helper()
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE devices SET kitchen_seen_at = kitchen_seen_at - make_interval(secs => $1)", seconds); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) missing(t *testing.T, device string) (names []string) {
	t.Helper()
	info := apitest.Want[apigen.DeviceInfo](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/device", Device: device})
	for _, s := range info.KitchenScreens {
		if s.Missing {
			names = append(names, s.Name)
		}
	}
	return names
}

func (f fixture) wantMissing(t *testing.T, device string, want ...string) {
	t.Helper()
	if got := f.missing(t, device); !slices.Equal(got, want) {
		t.Errorf("應該提醒 %v，實際 %v", want, got)
	}
}

func TestKitchenScreenMissing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, token := f.seat(t)
	counter, kitchen := f.bindNamed(t, "櫃台"), f.bindNamed(t, "廚房")
	f.looksAt(t, counter, onOther, true)

	t.Run("從來沒有用過廚房畫面的店不提醒", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusCreated, f.guestOrder(token, uuid.New(), 1, 60))
		f.kitchenAged(t, 3600)
		f.wantMissing(t, counter)
	})
	t.Run("畫面開著，或只漏掉一兩次回報，不提醒", func(t *testing.T) {
		f.looksAt(t, kitchen, onKitchen, true)
		f.wantMissing(t, counter)
		f.kitchenAged(t, 50)
		f.wantMissing(t, counter)
	})
	t.Run("超過 60 秒沒有訊號就提醒，恢復後消失", func(t *testing.T) {
		f.kitchenAged(t, 11)
		f.wantMissing(t, counter, "廚房")
		f.looksAt(t, kitchen, onKitchen, true)
		f.wantMissing(t, counter)
	})
	t.Run("休眠或關掉畫面也要提醒", func(t *testing.T) {
		f.looksAt(t, kitchen, onKitchen, false)
		f.kitchenAged(t, 61)
		f.wantMissing(t, counter, "廚房")
	})
	t.Run("停在輸入 PIN 的畫面看不到訂單，仍然要提醒", func(t *testing.T) {
		f.looksAt(t, kitchen, onPIN, true)
		f.wantMissing(t, counter, "廚房")
	})
	t.Run("主動換到其他頁面不提醒，只有一台平板的店會來回切換", func(t *testing.T) {
		f.looksAt(t, kitchen, onOther, true)
		f.kitchenAged(t, 3600)
		f.wantMissing(t, counter)
	})
	t.Run("兩台只有一台斷線時，只提醒那一台", func(t *testing.T) {
		bar := f.bindNamed(t, "吧台")
		f.looksAt(t, bar, onKitchen, true)
		f.kitchenAged(t, 61)
		f.looksAt(t, kitchen, onKitchen, true)
		f.wantMissing(t, counter, "吧台")
		f.looksAt(t, bar, onOther, true)
	})
	t.Run("餐點都上完了不提醒，打烊後關掉平板是正常的；又有新訂單才提醒", func(t *testing.T) {
		f.kitchenAged(t, 61)
		f.wantMissing(t, counter, "廚房")
		apitest.Want[any](t, f.API, http.StatusNoContent, served(f.visit(t, visit).Orders[0].Items[0], 1))
		f.wantMissing(t, counter)
		apitest.Want[any](t, f.API, http.StatusCreated, f.guestOrder(token, uuid.New(), 1, 60))
		f.wantMissing(t, counter, "廚房")
	})
}

func TestDismissKitchenScreen(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, token := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.guestOrder(token, uuid.New(), 1, 60))
	counter, kitchen := f.bindNamed(t, "櫃台"), f.bindNamed(t, "廚房")
	lose := func(t *testing.T) uuid.UUID {
		t.Helper()
		f.looksAt(t, kitchen, onKitchen, true)
		f.kitchenAged(t, 61)
		f.wantMissing(t, counter, "廚房")
		return apitest.Want[apigen.DeviceInfo](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/device", Device: counter}).KitchenScreens[0].DeviceId
	}
	dismiss := func(location string, id uuid.UUID, as string) apitest.Request {
		return apitest.Request{Method: "DELETE", Path: location + "/devices/" + id.String() + "/kitchen-screen", As: as}
	}

	t.Run("按了就消失，重複按也沒關係；再打開廚房又斷線會再提醒", func(t *testing.T) {
		id := lose(t)
		apitest.Want[any](t, f.API, http.StatusNoContent, dismiss(main, id, amy))
		f.wantMissing(t, counter)
		apitest.Want[any](t, f.API, http.StatusNoContent, dismiss(main, id, amy))
		lose(t)
	})
	t.Run("別的品牌不能按，不存在的裝置也不行", func(t *testing.T) {
		id := lose(t)
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", dismiss(main, id, ben))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", dismiss("/brands/ben-shop/locations/main", id, ben))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", dismiss(main, uuid.New(), amy))
		f.wantMissing(t, counter, "廚房")
	})
	t.Run("撤銷的裝置不再提醒", func(t *testing.T) {
		id := lose(t)
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: main + "/devices/" + id.String(), As: amy})
		f.wantMissing(t, counter)
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", dismiss(main, id, amy))
	})
}
