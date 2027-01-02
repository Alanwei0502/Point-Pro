package takeout_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 情境見 https://github.com/Alanwei0502/takotable/issues/222。

func cancel(order uuid.UUID, reason string) apitest.Request {
	return manage("POST", main+"/orders/"+order.String()+"/cancel", apigen.TakeoutCancellation{Reason: reason})
}

func serving(item apigen.OrderItem, quantity int) apitest.Request {
	return manage("PUT", main+"/order-items/"+item.Id.String()+"/served", apigen.ServedInput{Version: item.Version, ServedQuantity: quantity})
}

// refunds 是退款成功的筆數，以及還在退的筆數。
func (f openShop) refunds(t *testing.T) (done, waiting int) {
	t.Helper()
	err := f.DB.Admin.QueryRow(t.Context(), `
		SELECT count(*) FILTER (WHERE status = 'refunded'), count(*) FILTER (WHERE status = 'refunding') FROM line_payments`).Scan(&done, &waiting)
	if err != nil {
		t.Fatal(err)
	}
	return done, waiting
}

func (f openShop) wantRefunds(t *testing.T, done, waiting int) {
	t.Helper()
	if d, w := f.refunds(t); d != done || w != waiting {
		t.Errorf("預期已退款 %d 筆、退款中 %d 筆，實際 %d 筆、%d 筆", done, waiting, d, w)
	}
}

func (f openShop) voided(t *testing.T) int {
	t.Helper()
	n := 0
	for _, b := range f.bills(t).Bills {
		if b.VoidedAt != nil {
			n++
		}
	}
	return n
}

// manager 是可以核准作廢的店長。
func (f openShop) manager(t *testing.T) apigen.PinCredential {
	t.Helper()
	pin := apigen.PinCredential{EmployeeNumber: "1", Pin: "482913"}
	apitest.Want[any](t, f.API, http.StatusNoContent, manage("PUT", "/brands/sushi-go/pin", pin))
	return pin
}

func TestCancelTakeout(t *testing.T) {
	t.Parallel()

	t.Run("整張取消、作廢帳單、全額退款，廚房印取消單，顧客看到原因", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 1)
		f.kitchen(t)
		at := f.pickups(t)[1].At
		token := f.place(t, at)
		payment, _ := f.authorize(t, token)
		f.start(t)
		f.confirm(t, payment, apigen.Paid)
		o := f.orders(t)[0]

		stranger := cancel(o.Id, "")
		stranger.As = ben
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", stranger)
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", cancel(uuid.New(), ""))
		apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", cancel(o.Id, strings.Repeat("長", 101)))

		apitest.Want[any](t, f.API, http.StatusNoContent, cancel(o.Id, "鮭魚剛好用完了，很抱歉"))
		for _, link := range []string{token, payment} {
			if got := f.lookup(t, link, apigen.ShopCancelled); got.CancelReason != "鮭魚剛好用完了，很抱歉" || !got.Refunded || *got.Number != 1 {
				t.Errorf("顧客要看得到原因與已經退款：%+v", got)
			}
		}
		f.wantRefunds(t, 1, 0)
		if day := f.bills(t); day.Total != 0 || f.voided(t) != 1 || len(f.orders(t)) != 0 {
			t.Errorf("帳單應該作廢、不算營業額，訂單離開待出餐：%+v", day)
		}
		if got := f.tickets(t); len(got) != 2 || !strings.Contains(got[1], "【取消】") || !strings.Contains(got[1], "2× 鮭魚") {
			t.Errorf("預期一張新單、一張取消單：%v", got)
		}
		if !f.pickups(t)[1].Available {
			t.Error("取消之後取餐時間要空出來")
		}

		logs := apitest.Want[[]apigen.AuditLog](t, f.API, http.StatusOK, manage("GET", "/brands/sushi-go/audit-logs", nil))
		if l := logs[0]; l.Action != "takeout_cancelled" || l.Detail["total"] != "120" || l.Detail["order"] != "1" || l.Detail["reason"] != "鮭魚剛好用完了，很抱歉" {
			t.Errorf("操作紀錄不正確：%+v", l)
		}

		// 已經取消的，其他操作都不行；再取消一次也不會再退一次。
		apitest.Want[any](t, f.API, http.StatusNoContent, cancel(o.Id, "再按一次"))
		f.wantRefunds(t, 1, 0)
		if got := f.lookup(t, token, apigen.ShopCancelled); got.CancelReason != "鮭魚剛好用完了，很抱歉" {
			t.Errorf("原因不應該被蓋掉：%+v", got)
		}
		apitest.WantError(t, f.API, http.StatusConflict, "order_changed", serving(o.Items[0], 1)) // 還停在舊畫面的廚房
		apitest.WantError(t, f.API, http.StatusConflict, "takeout_cancelled", pickUp(o.Id))
		apitest.WantError(t, f.API, http.StatusConflict, "takeout_cancelled", manage("POST", main+"/orders/"+o.Id.String()+"/checkout", apigen.CheckoutInput{
			Method: apigen.CheckoutInputMethodCash, ExpectedTotal: 120,
		}))
	})

	t.Run("廚房還沒開始的，取消之後不會印任何單子", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		f.kitchen(t)
		at := f.pickups(t)[8].At
		token := f.paid(t, at)
		apitest.Want[any](t, f.API, http.StatusNoContent, cancel(f.orders(t)[0].Id, ""))
		f.printDue(t, at)
		if got := f.tickets(t); len(got) != 0 {
			t.Errorf("不應該印：%v", got)
		}
		if got := f.lookup(t, token, apigen.ShopCancelled); got.CancelReason != "" {
			t.Errorf("沒有寫原因：%+v", got)
		}
	})

	t.Run("已經上了一道，不能取消，也不能只取消其中一道", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		token := f.paid(t, f.pickups(t)[1].At)
		o := f.orders(t)[0]
		one := manage("POST", main+"/order-items/"+o.Items[0].Id.String()+"/cancel", apigen.CancelInput{Version: o.Items[0].Version, Quantity: 1})
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "takeout_cancelled_whole", one)
		f.serve(t, o.Items[0], 1)
		apitest.WantError(t, f.API, http.StatusConflict, "takeout_started", cancel(o.Id, ""))
		f.wantRefunds(t, 0, 0)
		f.start(t)
		f.lookup(t, token, apigen.Preparing)
	})

	t.Run("兩位店員同時取消，只退一次", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		f.paid(t, f.pickups(t)[1].At)
		id := f.orders(t)[0].Id
		for _, code := range f.Together(t, "locations", cancel(id, "a"), cancel(id, "b")) {
			if code != http.StatusNoContent {
				t.Errorf("兩個人都應該成功，實際 %d", code)
			}
		}
		f.wantRefunds(t, 1, 0)
	})

	t.Run("廚房正在上菜時取消，只有一邊成功", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		f.paid(t, f.pickups(t)[1].At)
		o := f.orders(t)[0]
		codes := f.Together(t, "order_items", cancel(o.Id, ""), serving(o.Items[0], 1))
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusNoContent, http.StatusConflict}) {
			t.Fatalf("預期一邊成功、一邊 409：%v", codes)
		}
		// 不論誰贏，都不能退了錢卻還留著上過的菜。
		if done, _ := f.refunds(t); done == 1 && len(f.orders(t)) != 0 || done == 0 && f.orders(t)[0].Items[0].ServedQuantity != 1 {
			t.Errorf("結果不一致：退款 %d 筆，訂單 %+v", done, f.orders(t))
		}
	})

	t.Run("退款失敗，訂單仍然取消，背景重試到成功", func(t *testing.T) {
		t.Parallel()
		f := setupOpen(t, 5)
		token := f.paid(t, f.pickups(t)[1].At)
		f.LinePay.DropRequests(1)
		apitest.Want[any](t, f.API, http.StatusNoContent, cancel(f.orders(t)[0].Id, ""))
		f.wantRefunds(t, 0, 1)
		if got := f.lookup(t, token, apigen.ShopCancelled); got.Refunded {
			t.Error("還沒退成功，不能說已經退了")
		}
		f.settle(t)
		f.wantRefunds(t, 1, 0)
		if got := f.lookup(t, token, apigen.ShopCancelled); !got.Refunded {
			t.Error("重試成功之後要顯示已經退款")
		}
	})
}

// 做到一半要退款時，由店長作廢帳單。結果和取消一樣，不能再改收現金。
func TestVoidOnlineTakeout(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 1)
	f.kitchen(t)
	tea := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, manage("POST", "/brands/sushi-go/menu/items", f.item("紅茶", 30))).Id
	at := f.pickups(t)[1].At
	r := f.order(at)
	body := r.Body.(apigen.OnlineTakeoutInput)
	body.Items = append(body.Items, apigen.OrderLineInput{ItemId: tea, OptionIds: []uuid.UUID{}, Quantity: 1})
	body.ExpectedTotal = 150
	r.Body = body
	token := apitest.Want[apigen.TakeoutToken](t, f.API, http.StatusCreated, r).Token
	payment, _ := f.authorizeTotal(t, token, 150)
	f.start(t)
	f.confirm(t, payment, apigen.Paid)
	o := f.orders(t)[0]
	f.serve(t, o.Items[0], 2) // 鮭魚上完了，紅茶還沒

	bill := f.bills(t).Bills[0].Id
	apitest.Want[any](t, f.API, http.StatusNoContent, manage("POST", main+"/bills/"+bill.String()+"/void", f.manager(t)))
	f.lookup(t, token, apigen.ShopCancelled)
	f.wantRefunds(t, 1, 0)
	if got := f.orders(t); len(got) != 0 {
		t.Errorf("已經退款的不能再留在待出餐等著收錢：%+v", got)
	}
	got := f.tickets(t)
	if last := got[len(got)-1]; len(got) != 2 || !strings.Contains(last, "【取消】") || !strings.Contains(last, "紅茶") || strings.Contains(last, "鮭魚") {
		t.Errorf("取消單只列還沒上的：%v", got)
	}
	if !f.pickups(t)[1].Available {
		t.Error("作廢之後取餐時間要空出來")
	}
	f.printDue(t, time.Now())
	if len(f.tickets(t)) != 2 {
		t.Error("不應該再印")
	}
}
