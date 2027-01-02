package order_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 廚房忙不過來時，店員暫停顧客自己送單一段時間。

func pause(location string, minutes int) apitest.Request {
	return apitest.Request{Method: "PUT", Path: location + "/ordering-pause", As: amy, Body: apigen.OrderingPauseInput{Minutes: apigen.OrderingPauseInputMinutes(minutes)}}
}

func resume(location string) apitest.Request {
	return apitest.Request{Method: "DELETE", Path: location + "/ordering-pause", As: amy}
}

// pauseOf 是門市裝置看到的暫停。
func (f fixture) pauseOf(t *testing.T, device string) *apigen.OrderingPause {
	t.Helper()
	return apitest.Want[apigen.DeviceInfo](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/device", Device: device}).OrderingPause
}

func (f fixture) guestPage(t *testing.T, token string) apigen.GuestVisit {
	t.Helper()
	return apitest.Want[apigen.GuestVisit](t, f.API, http.StatusOK, apitest.Request{Method: "POST", Path: "/visits/lookup", Body: apigen.VisitToken{Token: token}})
}

func TestPauseOrdering(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, token := f.seat(t)
	device := f.bindDevice(t)
	earlier := f.guestOrder(token, uuid.New(), 1, 60)
	placed := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, earlier).Id
	done := func(t *testing.T, r apitest.Request) {
		t.Helper()
		apitest.Want[any](t, f.API, http.StatusNoContent, r)
	}

	if f.pauseOf(t, device) != nil || f.guestPage(t, token).OrderingPause != nil {
		t.Error("一開始沒有暫停")
	}
	done(t, pause(main, 15))

	t.Run("顧客不能送單，訊息說明幾點恢復", func(t *testing.T) {
		seen := f.pauseOf(t, device)
		if seen == nil || len(seen.LocalTime) != len("19:30") {
			t.Fatalf("門市裝置要看得到暫停到幾點：%+v", seen)
		}
		if e := apitest.Want[apigen.Error](t, f.API, http.StatusConflict, f.guestOrder(token, uuid.New(), 1, 60)); e.Code != "ordering_paused" || e.Subject == nil || *e.Subject != seen.LocalTime {
			t.Errorf("要說明幾點恢復：%+v", e)
		}
		if g := f.guestPage(t, token); g.OrderingPause == nil || g.OrderingPause.LocalTime != seen.LocalTime {
			t.Errorf("顧客點餐之前就要知道：%+v", g.OrderingPause)
		}
	})

	t.Run("暫停前就成立的訂單重送，回傳原本的訂單", func(t *testing.T) {
		if again := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, earlier).Id; again != placed {
			t.Errorf("應該回傳原本的訂單 %s，實際 %s", placed, again)
		}
	})

	t.Run("店員代點與外帶不受影響", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/orders", apigen.OrderInput{RequestId: uuid.New(), Items: f.lines(1), ExpectedTotal: 60}))
		apitest.Want[any](t, f.API, http.StatusCreated, post(main+"/orders", apigen.TakeoutOrderInput{CustomerName: "陳", RequestId: uuid.New(), Items: f.lines(1), ExpectedTotal: 60}))
	})

	t.Run("時間到自動恢復，不用有人按", func(t *testing.T) {
		f.pass(t, 14)
		apitest.WantError(t, f.API, http.StatusConflict, "ordering_paused", f.guestOrder(token, uuid.New(), 1, 60))
		before := f.guestPage(t, token).Version
		f.pass(t, 1)
		apitest.Want[any](t, f.API, http.StatusCreated, f.guestOrder(token, uuid.New(), 1, 60))
		if f.pauseOf(t, device) != nil {
			t.Error("門市裝置還顯示暫停")
		}
		if f.guestPage(t, token).Version == before {
			t.Error("顧客的頁面要跟著更新")
		}
	})

	t.Run("可以提早恢復，也可以從現在重新計算", func(t *testing.T) {
		done(t, pause(main, 60))
		long := f.pauseOf(t, device)
		done(t, pause(main, 30))
		if short := f.pauseOf(t, device); !short.Until.Before(long.Until) {
			t.Errorf("要照最後一次選的時間：%v → %v", long.Until, short.Until)
		}
		done(t, resume(main))
		apitest.Want[any](t, f.API, http.StatusCreated, f.guestOrder(token, uuid.New(), 1, 60))
		done(t, resume(main)) // 別人先恢復了也算成功
	})
}

// pass 讓目前的暫停過了 minutes 分鐘。
func (f fixture) pass(t *testing.T, minutes int) {
	t.Helper()
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE locations SET ordering_paused_until = ordering_paused_until - make_interval(mins => $1)", minutes); err != nil {
		t.Fatal(err)
	}
}

func TestPauseOrderingRefused(t *testing.T) {
	t.Parallel()
	f := setup(t)
	t.Run("別家門市不受影響", func(t *testing.T) {
		_, token := f.seat(t)
		f.Subscribe(t, "sushi-go", amy) // 免費方案只能有一家門市
		apitest.Want[any](t, f.API, http.StatusCreated, post("/brands/sushi-go/locations", apigen.Location{Slug: "taipei", Name: "台北店"}))
		apitest.Want[any](t, f.API, http.StatusNoContent, pause("/brands/sushi-go/locations/taipei", 15))
		apitest.Want[any](t, f.API, http.StatusCreated, f.guestOrder(token, uuid.New(), 1, 60))
	})
	t.Run("只能選 15、30 或 60 分鐘，也要有權限", func(t *testing.T) {
		for _, minutes := range []int{0, -15, 45, 600} {
			if rec := f.Do(t, pause(main, minutes)); rec.Code != http.StatusBadRequest {
				t.Errorf("%d 分鐘：預期 400，收到 %d", minutes, rec.Code)
			}
		}
		anonymous := pause(main, 15)
		anonymous.As = ""
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", anonymous)
		stranger := resume(main)
		stranger.As = ben
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", stranger)
	})
}
