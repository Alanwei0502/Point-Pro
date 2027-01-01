package bill_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

// 拆帳。情境見 https://github.com/Alanwei0502/takotable/issues/186。

func (f fixture) split(visit string, in apigen.SplitInput) apitest.Request {
	return apitest.Request{Method: "PUT", Path: visit + "/split", Operator: f.operator, Body: in}
}

func evenly(total, parts int) apigen.SplitInput {
	return apigen.SplitInput{ExpectedTotal: total, Parts: &parts}
}

// dineAndSplit 讓一桌點 quantity 份（每份 60 元），再均分成 parts 份。
func (f fixture) dineAndSplit(t *testing.T, quantity, parts int) (visit string, shares []apigen.BillShare) {
	t.Helper()
	visit = f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(quantity)))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.split(visit, evenly(60*quantity, parts)))
	return visit, f.visit(t, visit).Shares
}

func (f fixture) payShare(visit string, s apigen.BillShare, in apigen.CheckoutInput) apitest.Request {
	return f.post(visit+"/split/"+s.Id.String()+"/checkout", in)
}

func (f fixture) cancelSplit(visit string) apitest.Request {
	return apitest.Request{Method: "DELETE", Path: visit + "/split", Operator: f.operator}
}

func (f fixture) summary(t *testing.T) apigen.VisitSummary {
	t.Helper()
	floor := apitest.Want[apigen.Floor](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/floor", Operator: f.operator})
	if len(floor.Visits) != 1 {
		t.Fatalf("應該只有一組客人：%+v", floor.Visits)
	}
	return floor.Visits[0]
}

func TestSplitEvenlyAndPay(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, shares := f.dineAndSplit(t, 5, 3)
	if len(shares) != 3 || shares[0].Total != 100 || shares[0].Number != 1 || shares[2].Number != 3 {
		t.Fatalf("300 元應該均分成三份 100 元：%+v", shares)
	}
	if s := f.summary(t); s.Paid || s.PartlyPaid {
		t.Errorf("還沒有人付款：%+v", s)
	}

	t.Run("拆帳後不能一次付整桌", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "bill_split", f.post(visit+"/checkout", cash(300)))
	})
	t.Run("金額不同就拒絕", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "total_changed", f.payShare(visit, shares[0], cash(300)))
	})

	first := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.payShare(visit, shares[0], cash(100))).Id

	t.Run("付了一份之後，訂單與拆法都固定", func(t *testing.T) {
		v := f.visit(t, visit)
		if s := f.summary(t); s.Paid || !s.PartlyPaid || v.Paid || !v.CanCheckout || !v.Shares[0].Paid || v.Shares[1].Paid {
			t.Errorf("應該是付了一部分：%+v %+v", s, v)
		}
		for name, r := range map[string]apitest.Request{
			"加點":   f.post(visit+"/orders", f.order(1)),
			"重新拆":  f.split(visit, evenly(300, 2)),
			"取消拆帳": f.cancelSplit(visit),
			"改折扣":  f.apply(visit, nil),
			"取消品項": f.post(main+"/order-items/"+v.Orders[0].Items[0].Id.String()+"/cancel", apigen.CancelInput{Version: 1, Quantity: 1}),
		} {
			t.Run(name, func(t *testing.T) { apitest.WantError(t, f.API, http.StatusConflict, "partly_paid", r) })
		}
		apitest.WantError(t, f.API, http.StatusConflict, "already_paid", f.payShare(visit, shares[0], cash(100)))
		apitest.WantError(t, f.API, http.StatusConflict, "visit_unpaid", f.post(visit+"/end", nil))
	})

	apitest.Want[any](t, f.API, http.StatusCreated, f.payShare(visit, shares[1], card(100)))
	apitest.Want[any](t, f.API, http.StatusCreated, f.payShare(visit, shares[2], cash(100)))
	if s, v := f.summary(t), f.visit(t, visit); !s.Paid || s.PartlyPaid || !v.Paid || v.CanCheckout {
		t.Errorf("全部付清才算已結帳：%+v %+v", s, v)
	}

	t.Run("帳單分開列，現金只算付現的那幾份", func(t *testing.T) {
		day := f.bills(t)
		var parts []int
		for _, b := range day.Bills {
			parts = append(parts, b.Share.Number*10+b.Share.Parts)
		}
		if slices.Sort(parts); day.Total != 300 || !slices.Equal(parts, []int{13, 23, 33}) {
			t.Errorf("帳單不正確：%+v", day)
		}
		wantCount(t, f.count(t, 200, false), 0, 200, 0, 0)
	})

	t.Run("營業額不變，熱銷餐點不重複計算", func(t *testing.T) {
		if s := f.sales(t, 1); s.Total != 300 || s.Items[0].Quantity != 5 || s.Items[0].Total != 300 {
			t.Errorf("營業額不正確：%+v", s)
		}
		rows := f.export(t, today(t), today(t))[1:]
		if len(rows) != 3 || rows[0][3] != "內用 A1（1／3）" {
			t.Errorf("下載的明細要看得出是哪一份：%v", rows)
		}
	})

	t.Run("作廢其中一份，只有那一份要重新付", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(first, "1", good))
		v := f.visit(t, visit)
		if v.Paid || v.Shares[0].Paid || !v.Shares[1].Paid || !v.Shares[2].Paid {
			t.Errorf("只有第一份變成未付：%+v", v.Shares)
		}
		if s := f.sales(t, 1); s.Total != 200 || s.Items[0].Quantity != 5 {
			t.Errorf("作廢一份後的營業額不正確：%+v", s)
		}
		apitest.Want[any](t, f.API, http.StatusCreated, f.payShare(visit, shares[0], card(100)))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))
	})

	t.Run("離席後作廢一份，仍然可以補收", func(t *testing.T) {
		again := f.bills(t).Bills[0]
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(again.Id, "1", good))
		share := shares[again.Share.Number-1]
		apitest.Want[any](t, f.API, http.StatusCreated, f.payShare(visit, share, cash(100)))
		if !f.visit(t, visit).Paid {
			t.Error("補收之後應該付清")
		}
	})
}

func TestSplitByItemsWithDiscountAndServiceCharge(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.chargeTenPercent(t)
	visit := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(4)))
	off := f.amountOff(t, "折 50", 50)
	apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(visit, &off))
	v := f.visit(t, visit) // 300 - 50 + 25 = 275
	one, four := v.Orders[0].Items[0].Id, v.Orders[1].Items[0].Id
	in := [][]apigen.ShareItem{{{ItemId: one, Quantity: 1}, {ItemId: four, Quantity: 1}}, {{ItemId: four, Quantity: 3}}}

	t.Run("沒有分完、沒有填或都填了", func(t *testing.T) {
		missing := [][]apigen.ShareItem{{{ItemId: one, Quantity: 1}}, {{ItemId: four, Quantity: 3}}}
		apitest.WantError(t, f.API, http.StatusBadRequest, "split_items", f.split(visit, apigen.SplitInput{ExpectedTotal: 275, Shares: &missing}))
		two := 2
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "split_kind", f.split(visit, apigen.SplitInput{ExpectedTotal: 275}))
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "split_kind", f.split(visit, apigen.SplitInput{ExpectedTotal: 275, Shares: &in, Parts: &two}))
		for _, n := range []int{0, 1, 21} {
			apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", f.split(visit, evenly(275, n)))
		}
		if len(f.visit(t, visit).Shares) != 0 {
			t.Error("失敗時不應該留下拆帳")
		}
	})

	apitest.Want[any](t, f.API, http.StatusNoContent, f.split(visit, apigen.SplitInput{ExpectedTotal: 275, Shares: &in}))
	shares := f.visit(t, visit).Shares
	if shares[0].Total != 110 || shares[1].Total != 165 || len(shares[0].Items) != 2 || len(shares[1].Items) != 1 {
		t.Fatalf("120 與 180 元各折 20、30，再加一成：%+v", shares)
	}
	for _, s := range shares {
		apitest.Want[any](t, f.API, http.StatusCreated, f.payShare(visit, s, cash(s.Total)))
	}
	for _, b := range f.bills(t).Bills {
		want := [2]int{20, 10}
		if b.Share.Number == 2 {
			want = [2]int{30, 15}
		}
		if b.Discount == nil || b.Discount.Name != "折 50" || b.Discount.Amount != want[0] || b.ServiceCharge != want[1] {
			t.Errorf("第 %d 份的折扣與服務費應該是 %v：%+v", b.Share.Number, want, b)
		}
	}
}

// 還沒有人付款時改變金額，原本的拆法就不算數了。
func TestSplitDroppedByChanges(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, shares := f.dineAndSplit(t, 2, 2)
	dropped := func(t *testing.T, r apitest.Request, code, total int) {
		t.Helper()
		apitest.Want[any](t, f.API, code, r)
		if got := f.visit(t, visit); len(got.Shares) != 0 || got.Charges.Total != total {
			t.Errorf("應該取消拆帳，總額 %d：%+v", total, got)
		}
		apitest.WantError(t, f.API, http.StatusConflict, "split_changed", f.payShare(visit, shares[0], cash(60)))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.split(visit, evenly(total, 2)))
	}
	item := f.visit(t, visit).Orders[0].Items[0].Id.String()
	half := f.percentOff(t, "五折", 50)
	dropped(t, f.post(visit+"/orders", f.order(1)), http.StatusCreated, 180)
	dropped(t, f.post(main+"/order-items/"+item+"/cancel", apigen.CancelInput{Version: 1, Quantity: 1}), http.StatusNoContent, 120)
	dropped(t, f.apply(visit, &half), http.StatusNoContent, 60)
	dropped(t, f.cancelSplit(visit), http.StatusNoContent, 60)

	t.Run("重新拆會取代先前的", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.split(visit, evenly(60, 4)))
		if got := f.visit(t, visit).Shares; len(got) != 4 || got[0].Total != 15 {
			t.Errorf("應該是四份 15 元：%+v", got)
		}
	})
	t.Run("金額太小不能拆", func(t *testing.T) {
		tiny := f.percentOff(t, "一折", 90)
		apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(visit, &tiny)) // 12 元
		apitest.WantError(t, f.API, http.StatusBadRequest, "split_too_many", f.split(visit, evenly(12, 13)))
	})
	t.Run("取消後可以整桌結帳，結帳後不能再拆", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.cancelSplit(visit))
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(12)))
		apitest.WantError(t, f.API, http.StatusConflict, "already_paid", f.split(visit, evenly(12, 2)))
		apitest.WantError(t, f.API, http.StatusConflict, "already_paid", f.cancelSplit(visit))
	})
}

func TestVoidEveryShareThenPayTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, shares := f.dineAndSplit(t, 2, 2)
	yesterday := today(t).Add(-time.Hour)
	for _, s := range shares {
		id := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.payShare(visit, s, cash(60))).Id
		f.backdate(t, id, yesterday)
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(id, "1", good))
	}
	// 都作廢之後又可以改。
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", card(180)))
	if got := f.billsOn(t, main, yesterday).Total; got != 180 {
		t.Errorf("重新結帳算在原本那一天：%d", got)
	}
}

func TestLeaveAfterPartlyPaid(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, shares := f.dineAndSplit(t, 5, 3)
	apitest.Want[any](t, f.API, http.StatusCreated, f.payShare(visit, shares[1], cash(100)))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/leave-unpaid", apigen.PinCredential{EmployeeNumber: "1", Pin: good}))
	if _, total := f.auditDetail(t, "visit_left_unpaid", "total"); total != "200" {
		t.Errorf("只記沒付的 200 元：%s", total)
	}
	apitest.WantError(t, f.API, http.StatusConflict, "visit_ended", f.payShare(visit, shares[0], cash(100)))
	if s := f.sales(t, 1); s.Total != 100 {
		t.Errorf("營業額只算收到的：%+v", s)
	}
}

func TestSplitAndLinePay(t *testing.T) {
	t.Parallel()
	f := setup(t)
	v := f.dine(t)
	lookup := func() apigen.GuestVisit {
		t.Helper()
		return apitest.Want[apigen.GuestVisit](t, f.API, http.StatusOK, guest("/visits/lookup", apigen.VisitToken{Token: v.qr}))
	}
	// 顧客已經打開 LINE Pay，店員才拆帳：回來時不會扣款。
	token, id := f.start(t, v.pay(60))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.split(v.visit, evenly(60, 2)))
	f.LinePay.Authorize(id)
	wantStatus(t, f.confirm(t, token), apigen.Failed)
	if _, charged, _ := f.LinePay.Last(); charged {
		t.Error("拆帳後不能扣整桌的錢")
	}
	apitest.WantError(t, f.API, http.StatusConflict, "bill_split", v.pay(60))
	if g := lookup(); !g.Split || g.PartlyPaid || g.Paid {
		t.Errorf("顧客要看得到已經拆帳：%+v", g)
	}

	shares := f.visit(t, v.visit).Shares
	apitest.Want[any](t, f.API, http.StatusCreated, f.payShare(v.visit, shares[0], cash(30)))
	if g := lookup(); !g.Split || !g.PartlyPaid || g.Paid {
		t.Errorf("顧客要看得到付了一部分：%+v", g)
	}
	apitest.WantError(t, f.API, http.StatusConflict, "partly_paid", guest("/visits/orders", apigen.GuestOrderInput{
		Token: v.qr, RequestId: uuid.New(), ExpectedTotal: 60, Items: f.order(1).Items,
	}))
	// 還沒付的人仍然可以叫店員來結帳。
	apitest.Want[any](t, f.API, http.StatusNoContent, guest("/visits/call", apigen.StaffCallInput{Token: v.qr, Kind: apigen.Checkout}))
}

func wantCodes(t *testing.T, got []int, want ...int) {
	t.Helper()
	if slices.Sort(got); !slices.Equal(got, want) {
		t.Errorf("狀態碼應該是 %v：%v", want, got)
	}
}

func TestSplitAtTheSameTime(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, shares := f.dineAndSplit(t, 2, 2)
	t.Run("兩個櫃台同時收同一份，只收一次", func(t *testing.T) {
		r := f.payShare(visit, shares[0], cash(60))
		wantCodes(t, f.Together(t, "locations", r, r), http.StatusCreated, http.StatusConflict)
		if got := f.bills(t).Total; got != 60 {
			t.Errorf("只收一次 60 元：%d", got)
		}
	})
	t.Run("同時收不同的兩份都成功", func(t *testing.T) {
		visit, shares := func() (string, []apigen.BillShare) {
			apitest.Want[any](t, f.API, http.StatusCreated, f.payShare(visit, shares[1], cash(60)))
			apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))
			return f.dineAndSplit(t, 2, 2)
		}()
		wantCodes(t, f.Together(t, "locations", f.payShare(visit, shares[0], cash(60)), f.payShare(visit, shares[1], card(60))), http.StatusCreated, http.StatusCreated)
		if !f.visit(t, visit).Paid {
			t.Error("兩份都付了就是付清")
		}
	})
}

func TestSharePaidWhileOrdering(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, shares := f.dineAndSplit(t, 2, 2)
	// 誰先都可以，但不能收了舊的金額又多出沒收到錢的訂單。
	codes := f.Together(t, "locations", f.payShare(visit, shares[0], cash(60)), f.post(visit+"/orders", f.order(1)))
	wantCodes(t, codes, http.StatusCreated, http.StatusConflict)
	if v := f.visit(t, visit); (v.Charges.Total == 120) != (len(v.Shares) == 2 && v.Shares[0].Paid) {
		t.Errorf("收款與加點只能成立一個：%+v", v)
	}
}

func TestSplitRefused(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit, shares := f.dineAndSplit(t, 2, 2)
	other := strings.Replace(visit, "/main", "/other", 1)
	apitest.WantError(t, f.API, http.StatusConflict, "total_changed", f.split(visit, evenly(60, 2)))
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", f.split(main+"/visits/"+uuid.NewString(), evenly(120, 2)))
	unknown := shares[0]
	unknown.Id = uuid.New()
	apitest.WantError(t, f.API, http.StatusConflict, "split_changed", f.payShare(visit, unknown, cash(60)))
	r := f.split(other, evenly(120, 2))
	if code := f.Do(t, r).Code; code != http.StatusForbidden && code != http.StatusNotFound {
		t.Errorf("別家門市不能拆帳：%d", code)
	}
	r = f.split(visit, evenly(120, 2))
	r.Operator = ""
	apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", r)

	empty := f.cancelSplit(visit)
	apitest.Want[any](t, f.API, http.StatusNoContent, empty)
	apitest.Want[any](t, f.API, http.StatusNoContent, empty) // 重送也沒關係
}

func TestShareReceipts(t *testing.T) {
	t.Parallel()
	f, _, p := setupCounter(t)
	withReceipt := func(in apigen.CheckoutInput) apigen.CheckoutInput {
		yes := true
		in.PrintReceipt = &yes
		return in
	}
	visit := f.seat(t)
	f.chargeTenPercent(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(2)))

	apitest.Want[any](t, f.API, http.StatusNoContent, f.split(visit, evenly(120, 3)))
	apitest.Want[any](t, f.API, http.StatusCreated, f.payShare(visit, f.visit(t, visit).Shares[1], withReceipt(cash(40))))
	got := f.waiting(t)
	for _, line := range []string{"A1（2／3）", "2× 鮭魚|$120", "整桌合計|$120", "均分 3 份", "總計|$40"} {
		if !strings.Contains(got, line) {
			t.Errorf("均分的明細應該有 %q：\n%s", line, got)
		}
	}
	wantCounter(t, "均分的一份", p, 1, 1)
	apitest.Want[any](t, f.API, http.StatusNoContent, f.void(f.bills(t).Bills[0].Id, "1", good))
	wantCounter(t, "退還現金", p, 1, 2)

	off := f.amountOff(t, "折 20", 20)
	apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(visit, &off))
	item := f.visit(t, visit).Orders[0].Items[0].Id
	one := [][]apigen.ShareItem{{{ItemId: item, Quantity: 1}}, {{ItemId: item, Quantity: 1}}}
	apitest.Want[any](t, f.API, http.StatusNoContent, f.split(visit, apigen.SplitInput{ExpectedTotal: 100, Shares: &one}))
	apitest.Want[any](t, f.API, http.StatusCreated, f.payShare(visit, f.visit(t, visit).Shares[0], withReceipt(card(50))))
	got = f.waiting(t)
	for _, line := range []string{"A1（1／2）", "1× 鮭魚|$60", "小計|$60", "折 20|-$10", "總計|$50"} {
		if !strings.Contains(got, line) {
			t.Errorf("依品項的明細應該有 %q：\n%s", line, got)
		}
	}
}
