package takeout_test

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"path"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
	"github.com/Alanwei0502/takotable/apps/api/internal/devlinepay"
)

// 情境見 https://github.com/Alanwei0502/takotable/issues/220。

// openShop 是已經開放線上外帶的門市，賣 60 元的鮭魚。
type openShop struct {
	fixture
	category, salmon uuid.UUID
}

func setupOpen(t *testing.T, perTime int) openShop {
	t.Helper()
	f := openShop{fixture: setup(t)}
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
		Method: "PUT", Path: main + "/line-pay", As: amy, Body: apigen.LinePayInput{ChannelId: devlinepay.ChannelID, ChannelSecret: devlinepay.ChannelSecret},
	})
	apitest.Want[any](t, f.API, http.StatusNoContent, setting(true, 30, perTime))
	f.category = apitest.Want[apigen.Created](t, f.API, http.StatusCreated, manage("POST", "/brands/sushi-go/menu/categories", apigen.CategoryInput{Name: "壽司"})).Id
	f.salmon = apitest.Want[apigen.Created](t, f.API, http.StatusCreated, manage("POST", "/brands/sushi-go/menu/items", f.item("鮭魚", 60))).Id
	return f
}

func manage(method, target string, body any) apitest.Request {
	return apitest.Request{Method: method, Path: target, As: amy, Body: body}
}

func (f openShop) item(name string, price int) apigen.MenuItemInput {
	return apigen.MenuItemInput{CategoryId: f.category, Name: name, Price: price, OptionGroups: []apigen.MenuOptionGroupInput{}}
}

func (f openShop) edit(name string, price int) apitest.Request {
	return manage("PUT", "/brands/sushi-go/menu/items/"+f.salmon.String(), f.item(name, price))
}

func (f openShop) sell(a apigen.Availability) apitest.Request {
	return manage("PUT", main+"/availability/"+f.salmon.String(), apigen.AvailabilityInput{Availability: a})
}

// pickups 是今天的取餐時間。
func (f openShop) pickups(t *testing.T) []apigen.PickupTime {
	t.Helper()
	return apitest.Want[apigen.TakeoutTimes](t, f.API, http.StatusOK, times).Times
}

// order 是一張鮭魚兩份的外帶，每次都是不同的顧客。
func (f openShop) order(at time.Time) apitest.Request {
	return apitest.Request{
		Method: "POST", Path: "/shops/sushi-go/locations/main/takeout-orders", ClientIP: fmt.Sprintf("2001:db8:%x:%x::1", rand.IntN(1<<16), rand.IntN(1<<16)),
		Body: apigen.OnlineTakeoutInput{
			RequestId: uuid.New(), PickupAt: at, Name: "陳小姐", Phone: "0912-345-678", ExpectedTotal: 120,
			Items: []apigen.OrderLineInput{{ItemId: f.salmon, OptionIds: []uuid.UUID{}, Quantity: 2, Note: "不要芥末"}},
		},
	}
}

func (f openShop) place(t *testing.T, at time.Time) (token string) {
	t.Helper()
	return apitest.Want[apigen.TakeoutToken](t, f.API, http.StatusCreated, f.order(at)).Token
}

func guest(target string, body any) apitest.Request {
	return apitest.Request{Method: "POST", Path: target, Body: body}
}

func pay(token string) apitest.Request {
	return guest("/takeouts/pay", apigen.GuestPayInput{Token: token, ExpectedTotal: 120})
}

// authorize 讓顧客在 LINE Pay 按下付款，回傳回到網站時網址裡的 token。
func (f openShop) authorize(t *testing.T, token string) (payment string, transaction int64) {
	t.Helper()
	return f.authorizeTotal(t, token, 120)
}

func (f openShop) authorizeTotal(t *testing.T, token string, total int) (payment string, transaction int64) {
	t.Helper()
	link := apitest.Want[apigen.PaymentLink](t, f.API, http.StatusCreated, guest("/takeouts/pay", apigen.GuestPayInput{Token: token, ExpectedTotal: total})).Url
	transaction, err := strconv.ParseInt(path.Base(link), 10, 64)
	if err != nil {
		t.Fatalf("付款網址不正確：%s", link)
	}
	f.LinePay.Authorize(transaction)
	return path.Base(f.LinePay.ConfirmURL(transaction)), transaction
}

func (f openShop) confirm(t *testing.T, payment string, want apigen.LinePaymentStatus) {
	t.Helper()
	got := apitest.Want[apigen.GuestPayment](t, f.API, http.StatusOK, guest("/payments/confirm", apigen.PaymentToken{Token: payment}))
	if got.Status != want || !got.Takeout {
		t.Fatalf("付款狀態預期 %s，收到 %+v", want, got)
	}
}

func (f openShop) lookup(t *testing.T, token string, want apigen.OnlineTakeoutStatus) apigen.OnlineTakeout {
	t.Helper()
	got := apitest.Want[apigen.OnlineTakeout](t, f.API, http.StatusOK, guest("/takeouts/lookup", apigen.TakeoutToken{Token: token}))
	if got.Status != want {
		t.Fatalf("訂單狀態預期 %s，收到 %+v", want, got)
	}
	return got
}

func (f openShop) orders(t *testing.T) []apigen.Order {
	t.Helper()
	return apitest.Want[apigen.PendingOrders](t, f.API, http.StatusOK, manage("GET", main+"/orders", nil)).Orders
}

func (f openShop) bills(t *testing.T) apigen.BillDay {
	t.Helper()
	return apitest.Want[apigen.BillDay](t, f.API, http.StatusOK, manage("GET", main+"/bills", nil))
}

func (f openShop) notCharged(t *testing.T) {
	t.Helper()
	if _, charged, _ := f.LinePay.Last(); charged {
		t.Error("不應該扣款")
	}
	if len(f.orders(t)) != 0 || len(f.bills(t).Bills) != 0 {
		t.Error("不應該有訂單與帳單")
	}
}

// expire 讓目前所有的保留都過期。
func (f openShop) expire(t *testing.T) {
	t.Helper()
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE online_takeouts SET hold_until = now() - interval '1 second'"); err != nil {
		t.Fatal(err)
	}
}

func (f openShop) settle(t *testing.T) {
	t.Helper()
	if err := f.Payments.Settle(t.Context(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func TestOrderStandsOncePaid(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	at := f.pickups(t)[1].At
	token := f.place(t, at)

	got := f.lookup(t, token, apigen.Unpaid)
	if got.Number != nil || got.Total != 120 || !got.PickupAt.Equal(at) || len(got.Items) != 1 || got.Items[0].Name != "鮭魚" || got.Items[0].Note != "不要芥末" {
		t.Errorf("付款前就要看得到內容，但還沒有號碼：%+v", got)
	}
	f.notCharged(t) // 還沒付款，店家完全看不到

	payment, _ := f.authorize(t, token)
	f.notCharged(t)
	f.confirm(t, payment, apigen.Paid)
	f.confirm(t, payment, apigen.Paid) // 重新整理頁面

	// 在 LINE 裡付款的人可能換了瀏覽器，只有付款連結，也要看得到訂單。
	for _, link := range []string{token, payment} {
		if got := f.lookup(t, link, apigen.Accepted); got.Number == nil || *got.Number != 1 || got.Items[0].Quantity != 2 {
			t.Errorf("成立之後應該有號碼：%+v", got)
		}
	}
	orders := f.orders(t)
	if len(orders) != 1 {
		t.Fatalf("應該剛好有一張訂單：%+v", orders)
	}
	o := orders[0]
	if !o.Paid || o.Number != 1 || *o.CustomerName != "陳小姐" || o.PlacedBy != nil || o.Online == nil || !o.Online.PickupAt.Equal(at) || o.Online.Phone != "0912-345-678" {
		t.Errorf("門市看到的訂單不正確：%+v", o)
	}
	day := f.bills(t)
	if len(day.Bills) != 1 || day.Total != 120 || day.Bills[0].Method != apigen.PaymentMethodLinePay || day.Bills[0].Cashier != nil {
		t.Errorf("帳單不正確：%+v", day)
	}
	apitest.WantError(t, f.API, http.StatusConflict, "already_paid", pay(token))
}

func TestPickupTimeFull(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 1)
	at := f.pickups(t)[1].At
	available := func(want bool) {
		t.Helper()
		if got := f.pickups(t)[1]; !got.At.Equal(at) || got.Available != want {
			t.Fatalf("%v 應該可以選：%v，實際 %+v", at, want, got)
		}
	}
	available(true)
	codes := f.Together(t, "locations", f.order(at), f.order(at))
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusCreated, http.StatusConflict}) {
		t.Fatalf("只有一個人能拿到最後一張：%v", codes)
	}
	available(false)
	apitest.WantError(t, f.API, http.StatusConflict, "pickup_time_full", f.order(at))
	f.place(t, f.pickups(t)[2].At) // 別的時間不受影響

	f.expire(t)
	available(true)
	payment, _ := f.authorize(t, f.place(t, at))
	f.confirm(t, payment, apigen.Paid)
	f.expire(t)
	available(false) // 已經成立的一直佔用名額
}

func TestPayingAfterTheHold(t *testing.T) {
	t.Parallel()

	t.Run("還在保留期間，付款花了幾分鐘而來不及準備、或名額減少，也照常成立", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 2)
		at := f.pickups(t)[0].At
		first, second := f.place(t, at), f.place(t, at)
		// 準備時間變長，和時間過去了的效果相同：這個取餐時間已經不能選。
		apitest.Want[any](t, f.API, http.StatusNoContent, setting(true, 180, 1))
		for _, token := range []string{first, second} {
			payment, _ := f.authorize(t, token)
			f.confirm(t, payment, apigen.Paid)
			f.lookup(t, token, apigen.Accepted)
		}
	})
	t.Run("名額還在，照常成立", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 1)
		token := f.place(t, f.pickups(t)[1].At)
		payment, _ := f.authorize(t, token)
		f.expire(t)
		f.lookup(t, token, apigen.Expired)
		f.confirm(t, payment, apigen.Paid)
		f.lookup(t, token, apigen.Accepted)
	})
	t.Run("名額被別人訂走，不扣款", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 1)
		at := f.pickups(t)[1].At
		token := f.place(t, at)
		payment, _ := f.authorize(t, token)
		f.expire(t)
		f.place(t, at)
		f.confirm(t, payment, apigen.Failed)
		f.notCharged(t)
		apitest.WantError(t, f.API, http.StatusConflict, "pickup_time_full", pay(token))
	})
	t.Run("已經來不及準備，不扣款", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 1)
		payment, _ := f.authorize(t, f.place(t, f.pickups(t)[0].At))
		f.expire(t)
		apitest.Want[any](t, f.API, http.StatusNoContent, setting(true, 180, 1))
		f.confirm(t, payment, apigen.Failed)
		f.notCharged(t)
	})
}

// 顧客在 LINE Pay 的那幾分鐘發生的事。都還沒扣款，所以不用退。
func TestNotChargedWhenTheShopChanged(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		code   string
		change func(t *testing.T, f openShop)
	}{
		"售完": {"item_unavailable", func(t *testing.T, f openShop) {
			apitest.Want[any](t, f.API, http.StatusNoContent, f.sell(apigen.SoldOut))
		}},
		"改價": {"price_changed", func(t *testing.T, f openShop) {
			apitest.Want[any](t, f.API, http.StatusNoContent, f.edit("鮭魚", 70))
		}},
		"刪除餐點": {"item_unavailable", func(t *testing.T, f openShop) {
			apitest.Want[any](t, f.API, http.StatusNoContent, manage("DELETE", "/brands/sushi-go/menu/items/"+f.salmon.String(), nil))
		}},
		"暫停接單": {"ordering_paused", func(t *testing.T, f openShop) {
			apitest.Want[any](t, f.API, http.StatusNoContent, manage("PUT", main+"/ordering-pause", apigen.OrderingPauseInput{Minutes: 30}))
		}},
		"停止線上外帶": {"takeout_closed", func(t *testing.T, f openShop) {
			apitest.Want[any](t, f.API, http.StatusNoContent, setting(false, 30, 5))
		}},
		"移除 LINE Pay": {"takeout_closed", func(t *testing.T, f openShop) {
			apitest.Want[any](t, f.API, http.StatusNoContent, manage("DELETE", main+"/line-pay", nil))
		}},
		"店裡斷網": {"location_offline", func(t *testing.T, f openShop) {
			device := apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, manage("POST", main+"/devices", apigen.DeviceInput{Name: "櫃台"})).Token
			apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: "/device/presence", Device: device, Body: apigen.ReportPresenceJSONBody{Watching: true}})
			if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE devices SET reported_at = now() - interval '2 minutes'"); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setupOpen(t, 5)
			at := f.pickups(t)[1].At
			token := f.place(t, at)
			payment, _ := f.authorize(t, token)
			c.change(t, f)
			f.confirm(t, payment, apigen.Failed)
			f.notCharged(t)
			// 再付一次與重新點一張，也都說得出原因。
			apitest.WantError(t, f.API, http.StatusConflict, c.code, pay(token))
			apitest.WantError(t, f.API, http.StatusConflict, c.code, f.order(at))
		})
	}
}

func TestUnknownPaymentKeepsThePickupTime(t *testing.T) {
	t.Parallel()
	setupUnknown := func(t *testing.T, lose func(f openShop)) (f openShop, at time.Time, token string, transaction int64) {
		t.Helper()
		f = setupOpen(t, 1)
		at = f.pickups(t)[1].At
		token = f.place(t, at)
		payment, transaction := f.authorize(t, token)
		lose(f)
		f.confirm(t, payment, apigen.Confirming)
		f.expire(t)
		// 可能已經扣款了，所以過了保留時間也不能給別人，也不能再付一次。
		f.lookup(t, token, apigen.Paying)
		apitest.WantError(t, f.API, http.StatusConflict, "pickup_time_full", f.order(at))
		apitest.WantError(t, f.API, http.StatusConflict, "payment_in_progress", pay(token))
		return f, at, token, transaction
	}
	t.Run("查明已經扣款，照扣款時的內容成立", func(t *testing.T) {
		t.Parallel()
		f, _, token, _ := setupUnknown(t, func(f openShop) { f.LinePay.LoseResponses(2) })
		// 等結果的時候餐點改名、改價、刪除，錢已經收了，都不影響。
		apitest.Want[any](t, f.API, http.StatusNoContent, f.edit("炙燒鮭魚", 90))
		apitest.Want[any](t, f.API, http.StatusNoContent, manage("DELETE", "/brands/sushi-go/menu/items/"+f.salmon.String(), nil))
		f.settle(t)
		f.settle(t) // 沒有事要做
		if got := f.lookup(t, token, apigen.Accepted); got.Items[0].Name != "鮭魚" || got.Items[0].UnitPrice != 60 {
			t.Errorf("應該照扣款時的內容：%+v", got.Items)
		}
		if day := f.bills(t); len(day.Bills) != 1 || day.Total != 120 {
			t.Errorf("應該剛好有一張帳單：%+v", day)
		}
	})
	t.Run("查明沒有扣款就釋放", func(t *testing.T) {
		t.Parallel()
		f, at, token, transaction := setupUnknown(t, func(f openShop) { f.LinePay.DropRequests(2) })
		f.LinePay.Cancel(transaction)
		f.settle(t)
		f.lookup(t, token, apigen.Expired)
		f.place(t, at)
	})
}

func TestPaidOnce(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	token := f.place(t, f.pickups(t)[1].At)
	// 在 LINE Pay 按取消或按了上一頁，再付一次：兩筆都授權了，也只扣一次。
	first, _ := f.authorize(t, token)
	second, last := f.authorize(t, token)
	f.confirm(t, first, apigen.Paid)
	f.confirm(t, second, apigen.Failed)
	if id, charged, _ := f.LinePay.Last(); id != last || charged {
		t.Error("第二筆不應該扣款")
	}
	if len(f.orders(t)) != 1 || len(f.bills(t).Bills) != 1 {
		t.Error("應該剛好有一張訂單與一張帳單")
	}

	// 兩個分頁同時回來。
	token = f.place(t, f.pickups(t)[1].At)
	first, _ = f.authorize(t, token)
	second, _ = f.authorize(t, token)
	codes := f.Together(t, "locations", guest("/payments/confirm", apigen.PaymentToken{Token: first}), guest("/payments/confirm", apigen.PaymentToken{Token: second}))
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusOK}) {
		t.Errorf("同時確認時收到 %v", codes)
	}
	if len(f.orders(t)) != 2 || len(f.bills(t).Bills) != 2 {
		t.Errorf("應該各只多一張：%d 張訂單", len(f.orders(t)))
	}
}

func TestResentTakeout(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 1)
	slots := f.pickups(t)
	r := f.order(slots[1].At)
	codes := f.Together(t, "locations", r, r)
	if !slices.Equal(codes, []int{http.StatusCreated, http.StatusCreated}) {
		t.Fatalf("重送應該得到同一張：%v", codes)
	}
	a, b := apitest.Want[apigen.TakeoutToken](t, f.API, http.StatusCreated, r), apitest.Want[apigen.TakeoutToken](t, f.API, http.StatusCreated, r)
	if a != b {
		t.Error("重送應該得到同一個連結")
	}
	for name, change := range map[string]func(in *apigen.OnlineTakeoutInput){
		"取餐時間": func(in *apigen.OnlineTakeoutInput) { in.PickupAt = slots[2].At },
		"電話":   func(in *apigen.OnlineTakeoutInput) { in.Phone = "0987-654-321" },
		"備註": func(in *apigen.OnlineTakeoutInput) {
			in.Items = []apigen.OrderLineInput{{ItemId: f.salmon, OptionIds: []uuid.UUID{}, Quantity: 2, Note: "多一點"}}
		},
	} {
		changed, in := r, r.Body.(apigen.OnlineTakeoutInput)
		change(&in)
		changed.Body = in
		t.Run("重送之前改了"+name, func(t *testing.T) {
			apitest.WantError(t, f.API, http.StatusConflict, "duplicate_request", changed)
		})
	}
	var count int
	if err := f.DB.Admin.QueryRow(t.Context(), "SELECT count(*) FROM online_takeouts").Scan(&count); err != nil || count != 1 {
		t.Errorf("應該只有一張：%d %v", count, err)
	}
}

func TestTakeoutRefused(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	slots := f.pickups(t)
	last := slots[len(slots)-1].At
	for name, at := range map[string]time.Time{
		"過去":       slots[0].At.Add(-2 * time.Hour),
		"來不及準備":    slots[0].At.Add(-15 * time.Minute),
		"不是整格":     slots[1].At.Add(time.Minute),
		"打烊之後":     last.Add(15 * time.Minute),
		"明天的同一個時間": slots[1].At.AddDate(0, 0, 1),
	} {
		t.Run(name, func(t *testing.T) {
			apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "pickup_time_invalid", f.order(at))
		})
	}
	with := func(change func(in *apigen.OnlineTakeoutInput)) apitest.Request {
		r := f.order(slots[1].At)
		in := r.Body.(apigen.OnlineTakeoutInput)
		change(&in)
		r.Body = in
		return r
	}
	apitest.WantError(t, f.API, http.StatusConflict, "price_changed", with(func(in *apigen.OnlineTakeoutInput) { in.ExpectedTotal = 1 }))
	apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", with(func(in *apigen.OnlineTakeoutInput) { in.Phone = "不告訴你" }))
	apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", with(func(in *apigen.OnlineTakeoutInput) { in.Items = []apigen.OrderLineInput{} }))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.edit("鮭魚", 0))
	apitest.WantError(t, f.API, http.StatusConflict, "nothing_to_pay", with(func(in *apigen.OnlineTakeoutInput) { in.ExpectedTotal = 0 }))

	for _, token := range []string{"", "unknown", uuid.NewString()} {
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", guest("/takeouts/lookup", apigen.TakeoutToken{Token: token}))
	}
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", pay("unknown"))
}

// 沒付款也會佔住取餐時間，所以限制同一個 IP 的次數，和訂位分開計算。
func TestTakeoutLimitPerAddress(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 99)
	at := f.pickups(t)[1].At
	from := func(ip string) apitest.Request {
		r := f.order(at)
		r.ClientIP = ip
		return r
	}
	for range 10 {
		apitest.Want[any](t, f.API, http.StatusCreated, from("203.0.113.1"))
	}
	apitest.WantError(t, f.API, http.StatusTooManyRequests, "too_many_requests", from("203.0.113.1"))
	apitest.Want[any](t, f.API, http.StatusCreated, from("203.0.113.2"))
}
