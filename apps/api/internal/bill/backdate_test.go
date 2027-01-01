package bill_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

// 斷網時先用紙本記帳，恢復後補登，見 docs/scenarios.md。

// receivedAt 把結帳改成補登，at 是實際收款的時間。
func receivedAt(in apigen.CheckoutInput, at time.Time) apigen.CheckoutInput {
	s := at.Format("2006-01-02T15:04")
	in.ReceivedAt = &s
	return in
}

// lastNight 是昨天 20:15，以門市的時區計算。
func lastNight(t *testing.T) time.Time {
	t.Helper()
	return today(t).AddDate(0, 0, -1).Add(20*time.Hour + 15*time.Minute)
}

func (f fixture) wantTotals(t *testing.T, before, now int) {
	t.Helper()
	if got := f.billsOn(t, main, lastNight(t)).Total; got != before {
		t.Errorf("昨天的實收應該是 %d：%d", before, got)
	}
	if got := f.bills(t).Total; got != now {
		t.Errorf("今天的實收應該是 %d：%d", now, got)
	}
}

func TestBackdatedCheckout(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.setCashFloat(t, 2000)
	night := lastNight(t)
	f.count(t, 2000, false)

	started := time.Now()
	f.dineAndPay(t, 1, receivedAt(cash(60), night))
	f.dineAndPay(t, 2, cash(120))

	t.Run("算在實際收款的那一天，沒有填時間的算在今天", func(t *testing.T) {
		f.wantTotals(t, 60, 120)
		if s := f.sales(t, 1); s.Total != 120 {
			t.Errorf("今天的營業額應該是 120：%d", s.Total)
		}
		if s := f.sales(t, 7); s.Total != 180 {
			t.Errorf("七天的營業額應該是 180：%d", s.Total)
		}
	})

	t.Run("帳單看得到實際收款與補登的時間", func(t *testing.T) {
		b := f.billsOn(t, main, night).Bills[0]
		if b.ReceivedAt == nil || !b.ReceivedAt.Equal(night) || b.PaidAt.Before(started.Add(-time.Minute)) {
			t.Errorf("時間不正確：%+v", b)
		}
		if b := f.bills(t).Bills[0]; b.ReceivedAt != nil {
			t.Errorf("不是補登的不應該有實際收款時間：%+v", b)
		}
	})

	t.Run("昨晚已經清點過，補登的現金算在下一次清點", func(t *testing.T) {
		wantCount(t, f.count(t, 2180, false), 2000, 180, 0, 2000)
	})

	t.Run("操作紀錄留下誰、金額與填寫的時間", func(t *testing.T) {
		if n := f.auditCount(t, "bill_backdated"); n != 1 {
			t.Fatalf("只有補登的要留下紀錄：%d", n)
		}
		actor, at := f.auditDetail(t, "bill_backdated", "receivedAt")
		_, total := f.auditDetail(t, "bill_backdated", "total")
		if actor != "小陳" || at != night.Format("2006-01-02 15:04") || total != "60" {
			t.Errorf("紀錄不正確：%s %s %s", actor, at, total)
		}
	})
}

func TestBackdatedTakeout(t *testing.T) {
	t.Parallel()
	f := setup(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(f.takeout(t, 2)+"/checkout", receivedAt(card(120), lastNight(t))))
	f.wantTotals(t, 120, 0)
}

func TestBackdatedAfterVoid(t *testing.T) {
	t.Parallel()
	f := setup(t)
	void := func(bill uuid.UUID) {
		t.Helper()
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(bill, "1", good))
	}
	bill, visit := f.dineAndPay(t, 1, cash(60))
	again := func(in apigen.CheckoutInput) uuid.UUID {
		t.Helper()
		return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(visit+"/checkout", in)).Id
	}
	f.wantTotals(t, 0, 60)

	// 忘了填時間：作廢後重新結帳並填上，改算在昨天。
	void(bill)
	bill = again(receivedAt(cash(60), lastNight(t)))
	f.wantTotals(t, 60, 0)

	// 之後只是改付款方式，沒有再填時間，仍然算在昨天，不會回到最早的那一張。
	void(bill)
	again(card(60))
	f.wantTotals(t, 60, 0)
}

func TestBackdatedRefused(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visit := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
	now := time.Now().In(today(t).Location())

	for name, at := range map[string]string{
		"未來":     now.Add(2 * time.Minute).Format("2006-01-02T15:04"),
		"超過七天前":  now.AddDate(0, 0, -7).Add(-2 * time.Minute).Format("2006-01-02T15:04"),
		"不存在的日期": "2026-02-30T12:00",
		"格式不對":   "昨天晚上",
		"空字串":    "",
		"帶時區的時間": "2026-12-31T20:15Z",
	} {
		t.Run(name, func(t *testing.T) {
			in := cash(60)
			in.ReceivedAt = &at
			apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "received_at_invalid", f.post(visit+"/checkout", in))
		})
	}
	if day := f.bills(t); len(day.Bills) != 0 {
		t.Errorf("被拒絕的不應該留下帳單：%+v", day.Bills)
	}
	// 剛好七天內的可以。
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", receivedAt(cash(60), now.AddDate(0, 0, -7).Add(2*time.Minute))))
}
