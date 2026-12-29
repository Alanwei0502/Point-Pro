package bill_test

import (
	"net/http"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/devlinepay"
)

// 收銀與打烊對帳時會遇到的情境，見 docs/scenarios.md。

func (f fixture) void(bill uuid.UUID, number, pin string) apitest.Request {
	return f.post(main+"/bills/"+bill.String()+"/void", apigen.PinCredential{EmployeeNumber: number, Pin: pin})
}

func (f fixture) billsOn(t *testing.T, location string, date time.Time) apigen.BillDay {
	t.Helper()
	return apitest.Want[apigen.BillDay](t, f.API, http.StatusOK, apitest.Request{
		Method: "GET", Path: location + "/bills?date=" + date.Format(time.DateOnly), As: amy,
	})
}

// backdate 把帳單改成在 at 結帳。
func (f fixture) backdate(t *testing.T, bill uuid.UUID, at time.Time) {
	t.Helper()
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE bills SET paid_at = $2, sold_at = $2 WHERE id = $1", bill, at); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) auditCount(t *testing.T, action string) (n int) {
	t.Helper()
	if err := f.DB.Admin.QueryRow(t.Context(), "SELECT count(*) FROM audit_logs WHERE action = $1", action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCheckoutTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)

	t.Run("兩個櫃台同時結同一桌，只收一次錢", func(t *testing.T) {
		visit := f.seat(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
		codes := f.Together(t, "locations", f.post(visit+"/checkout", cash(60)), f.post(visit+"/checkout", card(60)))
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusCreated, http.StatusConflict}) {
			t.Errorf("狀態碼不正確：%v", codes)
		}
		if day := f.bills(t); len(day.Bills) != 1 || day.Total != 60 {
			t.Errorf("應該只有一張帳單：%+v", day)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))
	})

	t.Run("收錢的同時客人又加點，不會有沒收到錢的訂單", func(t *testing.T) {
		visit := f.seat(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
		codes := f.Together(t, "locations", f.post(visit+"/checkout", cash(60)), f.post(visit+"/orders", f.order(1)))
		// 先收錢的話不能再點；先點的話金額不同，要重新確認。
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusCreated, http.StatusConflict}) {
			t.Errorf("只能有一邊成功：%v", codes)
		}
	})
}

func TestNothingOwed(t *testing.T) {
	t.Parallel()
	f := setup(t)

	t.Run("只看菜單沒有點餐就走，不用結帳", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(f.seat(t)+"/end", nil))
	})

	t.Run("整桌都是招待，不用結帳就能離席", func(t *testing.T) {
		var category uuid.UUID
		if err := f.DB.Admin.QueryRow(t.Context(), "SELECT id FROM menu_categories").Scan(&category); err != nil {
			t.Fatal(err)
		}
		free := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands/sushi-go/menu/items", As: amy, Body: apigen.MenuItemInput{
			CategoryId: category, Name: "招待小菜", Price: 0, OptionGroups: []apigen.MenuOptionGroupInput{},
		}}).Id
		visit := f.seat(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", apigen.OrderInput{
			RequestId: uuid.New(), Items: []apigen.OrderLineInput{{ItemId: free, Quantity: 2, OptionIds: []uuid.UUID{}}},
		}))
		if v := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: visit, As: amy}); v.CanCheckout {
			t.Error("沒有錢要收，不應該顯示結帳")
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))
	})

	t.Run("已經付清的誤按未付款離開，不會留下未付款的紀錄", func(t *testing.T) {
		visit := f.seat(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(60)))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/leave-unpaid", apigen.PinCredential{EmployeeNumber: "1", Pin: good}))
		if n := f.auditCount(t, "visit_left_unpaid"); n != 0 {
			t.Errorf("不應該有紀錄：%d", n)
		}
	})
}

func TestDailyBills(t *testing.T) {
	t.Parallel()
	f := setup(t)
	taipei, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	y, m, d := time.Now().In(taipei).Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, taipei)
	sell := func(quantity int, paidAt time.Time) uuid.UUID {
		t.Helper()
		visit := f.seat(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(quantity)))
		id := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(60*quantity))).Id
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))
		f.backdate(t, id, paidAt)
		return id
	}
	last := sell(1, midnight.Add(-time.Second))
	sell(2, midnight)
	yesterday := midnight.AddDate(0, 0, -1)

	t.Run("以門市當地的午夜分成兩天", func(t *testing.T) {
		if day := f.billsOn(t, main, yesterday); day.Total != 60 || len(day.Bills) != 1 {
			t.Errorf("昨天不正確：%+v", day)
		}
		if day := f.bills(t); day.Total != 120 || len(day.Bills) != 1 {
			t.Errorf("沒有指定日期就是今天：%+v", day)
		}
		if day := f.billsOn(t, main, midnight.AddDate(0, 0, 1)); day.Total != 0 || len(day.Bills) != 0 {
			t.Errorf("明天還沒有帳單：%+v", day)
		}
	})

	t.Run("隔天才作廢，只影響原本那一天", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(last, "1", good))
		if day := f.billsOn(t, main, yesterday); day.Total != 0 || len(day.Bills) != 1 || day.Bills[0].VoidedAt == nil {
			t.Errorf("作廢的帳單要留在昨天，但不計入實收：%+v", day)
		}
		if day := f.bills(t); day.Total != 120 {
			t.Errorf("今天不受影響：%+v", day)
		}
	})

	t.Run("收銀的店員離職之後，帳單仍然看得到是誰收的", func(t *testing.T) {
		staff := apitest.Want[[]apigen.Staff](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/staff", As: amy})
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: main + "/staff/" + staff[0].Id.String(), As: amy})
		if b := f.billsOn(t, main, midnight).Bills[0]; b.Cashier == nil || *b.Cashier != "小陳" {
			t.Errorf("收款的成員不正確：%+v", b)
		}
	})
}

// 作廢後改天才重新結帳。情境見 https://github.com/Alanwei0502/Point-Pro/issues/110。
func TestCheckoutAgainOnAnotherDay(t *testing.T) {
	t.Parallel()
	f := setup(t)
	now := time.Now()
	yesterday := now.AddDate(0, 0, -1)
	pay := func(subject string, in apigen.CheckoutInput) uuid.UUID {
		t.Helper()
		return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(subject+"/checkout", in)).Id
	}
	void := func(bill uuid.UUID) {
		t.Helper()
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(bill, "1", good))
	}
	wantTotals := func(before, today int) {
		t.Helper()
		if got := f.billsOn(t, main, yesterday).Total; got != before {
			t.Errorf("昨天的實收應該是 %d：%d", before, got)
		}
		if got := f.bills(t).Total; got != today {
			t.Errorf("今天的實收應該是 %d：%d", today, got)
		}
	}

	visit := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
	first := pay(visit, cash(60))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))
	f.backdate(t, first, yesterday)

	void(first)
	second := pay(visit, card(60))
	wantTotals(60, 0)
	bills := f.billsOn(t, main, yesterday).Bills
	if len(bills) != 2 || bills[0].Id != second || bills[0].Method != apigen.PaymentMethodCard || bills[0].PaidAt.Before(now.Add(-time.Minute)) {
		t.Errorf("新的帳單要排在作廢的前面，並留下真正結帳的時間：%+v", bills)
	}

	void(second)
	pay(visit, cash(60))
	wantTotals(60, 0)

	other := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(other+"/orders", f.order(2)))
	pay(other, cash(120))
	wantTotals(60, 120)

	takeout := main + "/orders/" + apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(main+"/orders", apigen.TakeoutOrderInput{
		RequestId: uuid.New(), CustomerName: "王先生", ExpectedTotal: 180, Items: f.order(3).Items,
	})).Id.String()
	bill := pay(takeout, cash(180))
	f.backdate(t, bill, yesterday)
	void(bill)
	pay(takeout, card(180))
	wantTotals(240, 120)
}

func TestApproval(t *testing.T) {
	t.Parallel()
	f := setup(t)
	taipei := strings.Replace(main, "/main", "/taipei", 1)
	f.Subscribe(t, "sushi-go", amy)
	apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands/sushi-go/locations", As: amy, Body: apigen.Location{Slug: "taipei", Name: "台北店"}})
	const kim = "kim@example.com"
	invitation := apitest.Want[apigen.InvitationToken](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands/sushi-go/invitations", As: amy, Body: map[string]any{
		"role": "manager", "displayName": "Kim", "locations": []string{"taipei"},
	}}).Token
	apitest.Want[any](t, f.API, http.StatusOK, apitest.Request{Method: "POST", Path: "/invitations/accept", As: kim, Body: apigen.InvitationTokenInput{Token: invitation}})
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: "/brands/sushi-go/pin", As: kim, Body: apigen.PinCredential{EmployeeNumber: "2", Pin: good}})

	visit := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
	bill := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(60))).Id

	t.Run("別家門市的店長不能核准", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "pin_incorrect", f.void(bill, "2", good))
	})

	t.Run("別家門市看不到，也不能作廢這裡的帳單", func(t *testing.T) {
		if day := f.billsOn(t, taipei, time.Now()); len(day.Bills) != 0 {
			t.Errorf("不應該看到別家的帳單：%+v", day)
		}
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{
			Method: "POST", Path: taipei + "/bills/" + bill.String() + "/void", As: amy, Body: apigen.PinCredential{EmployeeNumber: "2", Pin: good},
		})
	})

	t.Run("猜錯五次之後鎖定，正確的 PIN 也不能核准", func(t *testing.T) {
		for range 5 {
			apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "pin_incorrect", f.void(bill, "1", "000001"))
		}
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "pin_incorrect", f.void(bill, "1", good))
		if b := f.bills(t).Bills[0]; b.VoidedAt != nil {
			t.Error("帳單不應該被作廢")
		}
	})
}

// 客人吃到一半，平台停用了品牌：什麼都不能改；重新啟用後可以繼續結帳。
func TestSuspendedDuringService(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit := f.seat(t)
	token := path.Base(apitest.Want[apigen.OrderLink](t, f.API, http.StatusCreated, f.post(visit+"/order-link", nil)).Url)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
	suspend := func(suspended bool) {
		t.Helper()
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: "/platform/brands/sushi-go/suspension", As: "ops@example.com", PlatformAdmin: true, Body: apigen.SuspensionInput{Suspended: suspended},
		})
	}
	in := f.order(1)
	suspend(true)
	for _, r := range []apitest.Request{
		f.post(visit+"/orders", in), f.post(visit+"/checkout", cash(60)), f.post(visit+"/end", nil),
		guest("/visits/orders", apigen.GuestOrderInput{Token: token, RequestId: in.RequestId, Items: in.Items, ExpectedTotal: 60}),
	} {
		apitest.WantError(t, f.API, http.StatusForbidden, "brand_suspended", r)
	}
	suspend(false)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(60)))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))
}

func TestLinePayAtTheTable(t *testing.T) {
	t.Parallel()

	t.Run("同桌兩個人各自用手機付款，只扣一次", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		v := f.dine(t)
		first, id1 := f.start(t, v.pay(60))
		second, id2 := f.start(t, v.pay(60))
		f.LinePay.Authorize(id1)
		f.LinePay.Authorize(id2)
		confirm := func(token string) apitest.Request {
			return guest("/payments/confirm", apigen.PaymentToken{Token: token})
		}
		f.Together(t, "locations", confirm(first), confirm(second))
		got := []apigen.LinePaymentStatus{f.status(t, first), f.status(t, second)}
		slices.Sort(got)
		// 後送出的那筆會看到另一筆已付清或正在扣款，都不能扣款。
		if !slices.Equal(got, []apigen.LinePaymentStatus{apigen.Failed, apigen.Paid}) {
			t.Errorf("只能有一筆成功：%v", got)
		}
		if day := f.bills(t); len(day.Bills) != 1 || day.Total != 60 {
			t.Errorf("應該只有一張帳單：%+v", day)
		}
	})

	t.Run("授權之後店員取消了品項，不能照舊的金額扣款", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		apitest.Want[any](t, f.API, http.StatusNoContent, f.setLinePay(devlinepay.ChannelID, devlinepay.ChannelSecret))
		visit := f.seat(t)
		qr := path.Base(apitest.Want[apigen.OrderLink](t, f.API, http.StatusCreated, f.post(visit+"/order-link", nil)).Url)
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(2)))
		token, id := f.start(t, table{visit: visit, qr: qr}.pay(120))
		f.LinePay.Authorize(id)
		item := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: visit, As: amy}).Orders[0].Items[0]
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(main+"/order-items/"+item.Id.String()+"/cancel", apigen.CancelInput{Version: item.Version, Quantity: 1}))
		wantStatus(t, f.confirm(t, token), apigen.Failed)
	})

	t.Run("帳單作廢後，已經離席的客人不能再用手機付款", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		v := f.dine(t)
		old, id := f.start(t, v.pay(60)) // 付到一半，改在櫃台付現金
		f.LinePay.Authorize(id)
		bill := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(v.visit+"/checkout", cash(60))).Id
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(v.visit+"/end", nil))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(bill, "1", good))
		apitest.WantError(t, f.API, http.StatusConflict, "visit_ended", v.pay(60))
		wantStatus(t, f.confirm(t, old), apigen.Failed)
		if _, charged, _ := f.LinePay.Last(); charged {
			t.Error("不應該扣款")
		}
	})
}
