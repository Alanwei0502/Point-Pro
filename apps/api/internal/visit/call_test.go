package visit_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

// 客人用手機呼叫店員，見 docs/scenarios.md。

func call(token string, kind apigen.StaffCallKind) apitest.Request {
	return apitest.Request{Method: "POST", Path: "/visits/call", Body: apigen.StaffCallInput{Token: token, Kind: kind}}
}

func answer(visit string, kind apigen.StaffCallKind) apitest.Request {
	return apitest.Request{Method: "DELETE", Path: visit + "/calls/" + string(kind), As: amy}
}

func allowCalls(location string, enabled bool) apitest.Request {
	return apitest.Request{Method: "PUT", Path: location + "/staff-calls", As: amy, Body: apigen.StaffCallSetting{Enabled: enabled}}
}

// calls 是「現場」每一組客人還沒處理的呼叫。
func (f fixture) calls(t *testing.T, location string) []apigen.StaffCallKind {
	t.Helper()
	kinds := []apigen.StaffCallKind{}
	floor := apitest.Want[apigen.Floor](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: location + "/floor", As: amy})
	for _, v := range floor.Visits {
		for _, c := range v.Calls {
			if c.CalledAt.IsZero() {
				t.Error("要知道客人等了多久")
			}
			kinds = append(kinds, c.Kind)
		}
	}
	return kinds
}

func (f fixture) guest(t *testing.T, token string) apigen.GuestVisit {
	t.Helper()
	return apitest.Want[apigen.GuestVisit](t, f.API, http.StatusOK, lookup(token))
}

func (f fixture) wantCalls(t *testing.T, want ...apigen.StaffCallKind) {
	t.Helper()
	if got := f.calls(t, main); !slices.Equal(got, want) {
		t.Errorf("還沒處理的呼叫不正確：預期 %v，實際 %v", want, got)
	}
}

func TestCallStaff(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit := f.seat(t, nil, f.a1)
	token, friend := f.qr(t, visit), f.qr(t, visit)
	ok := func(t *testing.T, r apitest.Request) {
		t.Helper()
		apitest.Want[any](t, f.API, http.StatusNoContent, r)
	}

	t.Run("客人按要結帳，現場看得到是哪一桌、要什麼", func(t *testing.T) {
		if g := f.guest(t, token); !g.CallsEnabled || len(g.Calls) != 0 {
			t.Errorf("預設可以呼叫店員，一開始沒有呼叫：%+v", g)
		}
		ok(t, call(token, apigen.Checkout))
		f.wantCalls(t, apigen.Checkout)
		v := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: visit, As: amy})
		if len(v.Calls) != 1 || v.Calls[0].Kind != apigen.Checkout {
			t.Errorf("這組客人的頁面也要看得到：%+v", v.Calls)
		}
	})

	t.Run("同桌另一支手機再按一次，仍然只有一筆，兩支手機都看得到已經通知", func(t *testing.T) {
		ok(t, call(friend, apigen.Checkout))
		f.wantCalls(t, apigen.Checkout)
		for _, phone := range []string{token, friend} {
			if g := f.guest(t, phone); !slices.Equal(g.Calls, []apigen.StaffCallKind{apigen.Checkout}) {
				t.Errorf("客人的頁面不正確：%v", g.Calls)
			}
		}
	})

	t.Run("不同種類分開計算，先按的排前面", func(t *testing.T) {
		ok(t, call(token, apigen.Help))
		f.wantCalls(t, apigen.Checkout, apigen.Help)
	})

	t.Run("店員按已處理後消失，客人的頁面跟著更新，可以再按一次", func(t *testing.T) {
		before := f.guest(t, token).Version
		ok(t, answer(visit, apigen.Checkout))
		f.wantCalls(t, apigen.Help)
		if g := f.guest(t, token); g.Version == before || !slices.Equal(g.Calls, []apigen.StaffCallKind{apigen.Help}) {
			t.Errorf("客人的頁面沒有更新：%+v", g)
		}
		ok(t, answer(visit, apigen.Checkout)) // 兩位店員同時按，後到的也當作成功
		ok(t, call(token, apigen.Checkout))
		f.wantCalls(t, apigen.Help, apigen.Checkout)
	})

	t.Run("離席後自動結束，同一張桌子的下一組客人看不到，舊的網址也不能再按", func(t *testing.T) {
		ok(t, post(visit+"/end", nil))
		f.wantCalls(t)
		if v := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: visit, As: amy}); len(v.Calls) != 0 {
			t.Errorf("離席之後不應該還在等店員：%+v", v.Calls)
		}
		next := f.seat(t, nil, f.a1)
		f.wantCalls(t)
		if g := f.guest(t, f.qr(t, next)); len(g.Calls) != 0 {
			t.Errorf("下一組客人不應該看到：%v", g.Calls)
		}
		apitest.WantError(t, f.API, http.StatusConflict, "visit_ended", call(token, apigen.Help))
	})
}

func TestCallEndsAtCheckout(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit := f.seat(t, nil, f.a1)
	token := f.qr(t, visit)
	category := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post("/brands/sushi-go/menu/categories", apigen.CategoryInput{Name: "壽司"})).Id
	salmon := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post("/brands/sushi-go/menu/items", apigen.MenuItemInput{
		CategoryId: category, Name: "鮭魚", Price: 60, OptionGroups: []apigen.MenuOptionGroupInput{},
	})).Id
	apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/orders", apigen.OrderInput{
		RequestId: uuid.New(), ExpectedTotal: 60, Items: []apigen.OrderLineInput{{ItemId: salmon, Quantity: 1, OptionIds: []uuid.UUID{}}},
	}))
	apitest.Want[any](t, f.API, http.StatusNoContent, call(token, apigen.Checkout))

	apitest.Want[any](t, f.API, http.StatusCreated, post(visit+"/checkout", apigen.CheckoutInput{ExpectedTotal: 60, Method: "cash"}))
	f.wantCalls(t)

	t.Run("結完帳還坐著的客人可以請店員過來，但不能再要求結帳", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "already_paid", call(token, apigen.Checkout))
		apitest.Want[any](t, f.API, http.StatusNoContent, call(token, apigen.Help))
		f.wantCalls(t, apigen.Help)
	})
}

func TestCallTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)
	token := f.qr(t, f.seat(t, nil, f.a1))
	codes := f.Together(t, "visits", call(token, apigen.Help), call(token, apigen.Help), call(token, apigen.Help))
	if !slices.Equal(codes, []int{http.StatusNoContent, http.StatusNoContent, http.StatusNoContent}) {
		t.Errorf("每一支手機都要看到成功：%v", codes)
	}
	f.wantCalls(t, apigen.Help)
}

func TestCallStaffRefused(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit := f.seat(t, nil, f.a1)
	token := f.qr(t, visit)

	t.Run("店家離線時不能讓客人以為已經通知到了", func(t *testing.T) {
		device := apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, post(main+"/devices", apigen.DeviceInput{Name: "櫃台"})).Token
		report := apitest.Request{Method: "PUT", Path: "/device/presence", Device: device, Body: apigen.ReportPresenceJSONBody{Watching: true}}
		apitest.Want[any](t, f.API, http.StatusNoContent, report)
		if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE devices SET reported_at = reported_at - interval '61 seconds'"); err != nil {
			t.Fatal(err)
		}
		apitest.WantError(t, f.API, http.StatusConflict, "location_offline", call(token, apigen.Help))
		f.wantCalls(t)
		apitest.Want[any](t, f.API, http.StatusNoContent, report)
	})

	t.Run("門市關閉這個功能後不能呼叫，已經在等的客人仍然要處理", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, call(token, apigen.Help))
		apitest.Want[any](t, f.API, http.StatusNoContent, allowCalls(main, false))
		if s := apitest.Want[apigen.StaffCallSetting](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/staff-calls", As: amy}); s.Enabled {
			t.Error("設定沒有存起來")
		}
		if f.guest(t, token).CallsEnabled {
			t.Error("客人不應該看到按鈕")
		}
		apitest.WantError(t, f.API, http.StatusConflict, "staff_calls_disabled", call(token, apigen.Checkout))
		f.wantCalls(t, apigen.Help)
		apitest.Want[any](t, f.API, http.StatusNoContent, allowCalls(main, true))
	})

	t.Run("別家門市看不到也不能處理，別的品牌也不行", func(t *testing.T) {
		if got := f.calls(t, other); len(got) != 0 {
			t.Errorf("台北店不應該看到總店的呼叫：%v", got)
		}
		elsewhere := answer(other+visit[len(main):], apigen.Help)
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", elsewhere)
		stranger := answer(visit, apigen.Help)
		stranger.As = ben
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", stranger)
		f.wantCalls(t, apigen.Help)
	})

	t.Run("網址不對、種類不存在或沒有登入都不行", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", call("unknown", apigen.Help))
		if rec := f.Do(t, call(token, "water")); rec.Code != http.StatusBadRequest {
			t.Errorf("預期 400，收到 %d", rec.Code)
		}
		anonymous := answer(visit, apigen.Help)
		anonymous.As = ""
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", anonymous)
	})
}
