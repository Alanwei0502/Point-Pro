package takeout_test

import (
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/takeout"
)

// 情境見 https://github.com/Alanwei0502/takotable/issues/221。

// kitchen 設定一台廚房的出單機。
func (f openShop) kitchen(t *testing.T) {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusCreated, manage("POST", main+"/printers", apigen.NewPrinter{Name: "廚房"}))
	id := apitest.Want[[]apigen.Printer](t, f.API, http.StatusOK, manage("GET", main+"/printers", nil))[0].Id
	apitest.Want[any](t, f.API, http.StatusNoContent, manage("PUT", main+"/kitchen-printers", apigen.KitchenPrintersInput{
		Printers: []apigen.StationPrinter{{PrinterId: id}},
	}))
}

// tickets 是目前加入列印工作的廚房單。
func (f openShop) tickets(t *testing.T) []string {
	t.Helper()
	rows, err := f.DB.Admin.Query(t.Context(), "SELECT content::text FROM print_jobs ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var all []string
	for rows.Next() {
		var content string
		if err := rows.Scan(&content); err != nil {
			t.Fatal(err)
		}
		all = append(all, content)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return all
}

func (f openShop) printDue(t *testing.T, now time.Time) {
	t.Helper()
	if err := takeout.PrintDue(t.Context(), f.DB.App, slog.New(slog.DiscardHandler), now); err != nil {
		t.Fatal(err)
	}
}

// start 讓目前所有的線上外帶都該開始做了。
func (f openShop) start(t *testing.T) {
	t.Helper()
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE online_takeouts SET start_at = now() - interval '1 minute'"); err != nil {
		t.Fatal(err)
	}
}

// paid 是一張已經付清的外帶，回傳顧客的連結。
func (f openShop) paid(t *testing.T, at time.Time) string {
	t.Helper()
	token := f.place(t, at)
	payment, _ := f.authorize(t, token)
	f.confirm(t, payment, apigen.Paid)
	return token
}

func (f openShop) serve(t *testing.T, item apigen.OrderItem, quantity int) {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusNoContent, manage("PUT", main+"/order-items/"+item.Id.String()+"/served", apigen.ServedInput{
		Version: item.Version, ServedQuantity: quantity,
	}))
}

func pickUp(order uuid.UUID) apitest.Request {
	return manage("POST", main+"/orders/"+order.String()+"/pickup", nil)
}

func TestKitchenStartsInTime(t *testing.T) {
	t.Parallel()

	t.Run("晚一點才要拿的，到了該開始做的時間才印", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		f.kitchen(t)
		at := f.pickups(t)[8].At // 兩個小時之後
		token := f.paid(t, at)
		start := at.Add(-30 * time.Minute)

		// 待出餐從成立就看得到，提早知道今天有多少外帶。
		if o := f.orders(t); len(o) != 1 || !o[0].Online.StartAt.Equal(start) {
			t.Fatalf("待出餐要看得到，而且寫明什麼時候開始做：%+v", o)
		}
		f.lookup(t, token, apigen.Accepted)
		f.printDue(t, start.Add(-time.Second))
		if got := f.tickets(t); len(got) != 0 {
			t.Fatalf("還沒到時間不應該印：%v", got)
		}
		// 店長之後改了準備時間，已經收的單不會跟著變。
		apitest.Want[any](t, f.API, http.StatusNoContent, setting(true, 120, 5))
		f.printDue(t, start.Add(-time.Second))
		if got := f.tickets(t); len(got) != 0 {
			t.Fatalf("改了準備時間，已經收的單不應該提早印：%v", got)
		}
		for range 2 { // 背景工作會一直重複執行，只能印一張
			f.printDue(t, start)
		}
		got := f.tickets(t)
		if len(got) != 1 || !strings.Contains(got[0], "鮭魚") || !strings.Contains(got[0], "不要芥末") || !strings.Contains(got[0], "外帶 陳小姐") || !strings.Contains(got[0], " 取餐") {
			t.Errorf("預期剛好一張廚房單，有餐點、備註與取餐時間：%v", got)
		}
	})

	t.Run("已經該開始做的，成立時馬上印", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		f.kitchen(t)
		token := f.place(t, f.pickups(t)[0].At)
		payment, _ := f.authorize(t, token)
		f.start(t) // 付款拖了一下
		f.confirm(t, payment, apigen.Paid)
		if got := f.tickets(t); len(got) != 1 {
			t.Errorf("不用等背景工作就要印：%v", got)
		}
		f.printDue(t, time.Now())
		if got := f.tickets(t); len(got) != 1 {
			t.Errorf("背景工作不能再印一張：%v", got)
		}
		f.lookup(t, token, apigen.Preparing)
	})

	t.Run("還沒付款的不印", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		f.kitchen(t)
		f.place(t, f.pickups(t)[0].At)
		f.start(t)
		f.printDue(t, time.Now())
		if got := f.tickets(t); len(got) != 0 {
			t.Errorf("還沒付款不應該印：%v", got)
		}
	})

	t.Run("同時有兩個程式在跑也只印一張；停了超過一天就不補印", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		f.kitchen(t)
		at := f.pickups(t)[8].At
		f.paid(t, at)
		f.printDue(t, at.Add(24*time.Hour))
		if got := f.tickets(t); len(got) != 0 {
			t.Errorf("一天前的單子不應該印：%v", got)
		}
		done := make(chan error, 4)
		for range cap(done) {
			go func() { done <- takeout.PrintDue(t.Context(), f.DB.App, slog.New(slog.DiscardHandler), at) }()
		}
		for range cap(done) {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
		if got := f.tickets(t); len(got) != 1 {
			t.Errorf("預期剛好一張廚房單：%v", got)
		}
	})
}

func TestPickUp(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	times := f.pickups(t)
	later, sooner := f.paid(t, times[6].At), f.paid(t, times[2].At)
	orders := f.orders(t)
	if len(orders) != 2 || orders[0].Number != 2 {
		t.Fatalf("先要拿的排前面，和點餐的順序無關：%+v", orders)
	}
	o := orders[0]
	f.start(t)
	f.lookup(t, sooner, apigen.Preparing)
	apitest.WantError(t, f.API, http.StatusConflict, "order_not_ready", pickUp(o.Id))

	f.serve(t, o.Items[0], 1)
	f.lookup(t, sooner, apigen.Preparing) // 兩份只做好一份
	apitest.WantError(t, f.API, http.StatusConflict, "order_not_ready", pickUp(o.Id))
	f.serve(t, f.orders(t)[0].Items[0], 2)
	f.lookup(t, sooner, apigen.Ready)
	f.serve(t, f.orders(t)[0].Items[0], 1) // 按錯了，退回一份
	f.lookup(t, sooner, apigen.Preparing)
	f.serve(t, f.orders(t)[0].Items[0], 2)

	// 沒有人來拿的一直留著，過了好幾天也要找得到。
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE orders SET created_at = created_at - interval '3 days'"); err != nil {
		t.Fatal(err)
	}
	if got := f.orders(t); len(got) != 2 {
		t.Fatalf("還沒取餐的要留在待出餐：%+v", got)
	}

	// 別的品牌、別張訂單都不行。
	stranger := pickUp(o.Id)
	stranger.As = ben
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", stranger)
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", pickUp(uuid.New()))

	// 兩位店員同時按：兩個人都成功，結果只有一次。
	for _, code := range f.Together(t, "orders", pickUp(o.Id), pickUp(o.Id)) {
		if code != http.StatusNoContent {
			t.Errorf("兩位店員都應該成功，實際 %d", code)
		}
	}
	f.lookup(t, sooner, apigen.PickedUp)
	f.lookup(t, later, apigen.Preparing)
	if got := f.orders(t); len(got) != 1 || got[0].Number != 1 {
		t.Errorf("取餐之後離開清單，另一張還在：%+v", got)
	}
	// 沒收到回應再按一次也成功。
	apitest.Want[any](t, f.API, http.StatusNoContent, pickUp(o.Id))
}

// 店員在櫃台點的外帶沒有取餐這一步，結帳與上完菜就離開清單。
func TestCounterTakeoutIsNotPickedUp(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	apitest.Want[any](t, f.API, http.StatusCreated, manage("POST", main+"/orders", apigen.TakeoutOrderInput{
		RequestId: uuid.New(), CustomerName: "林先生", ExpectedTotal: 60,
		Items: []apigen.OrderLineInput{{ItemId: f.salmon, OptionIds: []uuid.UUID{}, Quantity: 1}},
	}))
	o := f.orders(t)[0]
	if o.Online != nil {
		t.Errorf("櫃台點的不是線上外帶：%+v", o)
	}
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", pickUp(o.Id))
}

// 情境見 https://github.com/Alanwei0502/takotable/issues/229，其他的在 order 的 TestKitchenScreenMissing。
func TestKitchenScreenMissingForTakeout(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	device := apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, manage("POST", main+"/devices", apigen.DeviceInput{Name: "廚房"})).Token
	screen := apigen.PresenceKitchen
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
		Method: "PUT", Path: "/device/presence", Device: device, Body: apigen.ReportPresenceJSONBody{Watching: true, Screen: &screen},
	})
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE devices SET kitchen_seen_at = now() - interval '2 minutes'"); err != nil {
		t.Fatal(err)
	}
	want := func(t *testing.T, missing bool) {
		t.Helper()
		info := apitest.Want[apigen.DeviceInfo](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/device", Device: device})
		if len(info.KitchenScreens) != 1 || info.KitchenScreens[0].Missing != missing {
			t.Errorf("應該是 missing=%v：%+v", missing, info.KitchenScreens)
		}
	}

	f.paid(t, f.pickups(t)[8].At) // 兩個小時之後
	t.Run("晚一點才要拿的，廚房本來就還看不到，不用提醒", func(t *testing.T) { want(t, false) })
	f.start(t)
	t.Run("到了該開始做的時間，廚房的畫面沒有開著就提醒", func(t *testing.T) { want(t, true) })
	apitest.Want[any](t, f.API, http.StatusNoContent, cancel(f.orders(t)[0].Id, ""))
	t.Run("取消之後不用做了，不再提醒", func(t *testing.T) { want(t, false) })
}
