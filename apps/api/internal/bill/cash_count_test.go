package bill_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

// 打烊時清點錢櫃的現金。情境見 https://github.com/Alanwei0502/Point-Pro/issues/142。

const cashCounts = main + "/cash-counts"

func (f fixture) setCashFloat(t *testing.T, amount int) {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusNoContent,
		apitest.Request{Method: "PUT", Path: main + "/cash-float", As: amy, Body: apigen.CashFloat{Amount: amount}})
}

func (f fixture) cashCounts(t *testing.T) apigen.CashCounts {
	t.Helper()
	return apitest.Want[apigen.CashCounts](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: cashCounts, Operator: f.operator})
}

// count 清點現金，回傳新的紀錄。
func (f fixture) count(t *testing.T, counted int, replace bool) apigen.CashCount {
	t.Helper()
	in := apigen.CashCountInput{Counted: counted, Replace: &replace}
	if before := f.cashCounts(t).Counts; len(before) > 0 {
		in.PreviousId = &before[0].Id
	}
	id := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(cashCounts, in)).Id
	c := f.cashCounts(t).Counts[0]
	if c.Id != id {
		t.Fatalf("最近的清點應該是 %s：%+v", id, c)
	}
	return c
}

// dineAndPay 讓一組客人用餐、付款並離席。
func (f fixture) dineAndPay(t *testing.T, quantity int, in apigen.CheckoutInput) (bill uuid.UUID, visit string) {
	t.Helper()
	visit = f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(quantity)))
	bill = apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(visit+"/checkout", in)).Id
	apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))
	return bill, visit
}

func wantCount(t *testing.T, c apigen.CashCount, opening, received, difference, closing int) {
	t.Helper()
	if c.Opening != opening || c.Received != received || c.Expected != opening+received || c.Difference != difference || c.Closing != closing {
		t.Errorf("預期原有 %d、收現金 %d、差額 %d、留下 %d，收到 %+v", opening, received, difference, closing, c)
	}
}

func TestCashCount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.setCashFloat(t, 2000)
	f.dineAndPay(t, 1, card(60))
	bill, visit := f.dineAndPay(t, 3, cash(180))
	yesterday, _ := f.dineAndPay(t, 5, cash(300))
	f.backdate(t, yesterday, today(t).Add(-time.Second))

	t.Run("第一次從今天 00:00 開始算，只算現金", func(t *testing.T) {
		c := f.count(t, 2180, false)
		wantCount(t, c, 2000, 180, 0, 2000)
		if !c.Since.Equal(today(t)) || c.CountedBy != "小陳" || c.Replaced {
			t.Errorf("清點不正確：%+v", c)
		}
	})

	t.Run("之後從上次留下的錢開始算", func(t *testing.T) {
		f.dineAndPay(t, 1, cash(60))
		wantCount(t, f.count(t, 1980, false), 2000, 60, -80, 1980)
	})

	t.Run("清點之後才作廢的要扣掉，改刷卡重新結帳的不算", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(bill, "1", good))
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", card(180)))
		wantCount(t, f.count(t, 1800, false), 1980, -180, 0, 1800)
	})

	t.Run("同一段時間內結帳又作廢，互相抵銷", func(t *testing.T) {
		bill, _ := f.dineAndPay(t, 2, cash(120))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(bill, "1", good))
		wantCount(t, f.count(t, 1800, false), 1800, 0, 0, 1800)
	})

	t.Run("改零用金只影響清點之後留下多少", func(t *testing.T) {
		f.setCashFloat(t, 1000)
		wantCount(t, f.count(t, 1800, false), 1800, 0, 0, 1000)
	})
}

func TestCashCountAgain(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.dineAndPay(t, 3, cash(180))
	first := f.count(t, 100, false)
	wantCount(t, first, 0, 180, -80, 0)
	f.dineAndPay(t, 1, cash(60))

	t.Run("重新清點從同一個時間開始算，舊的留著", func(t *testing.T) {
		c := f.count(t, 240, true)
		wantCount(t, c, 0, 240, 0, 0)
		if !c.Since.Equal(first.Since) {
			t.Errorf("應該從 %v 開始算：%v", first.Since, c.Since)
		}
		if all := f.cashCounts(t).Counts; len(all) != 2 || all[0].Replaced || !all[1].Replaced || all[1].Counted != 100 {
			t.Errorf("舊的要標示為已取代：%+v", all)
		}
	})

	t.Run("畫面不是最新的就不能送出", func(t *testing.T) {
		replace := true
		apitest.WantError(t, f.API, http.StatusConflict, "count_outdated", f.post(cashCounts, apigen.CashCountInput{Counted: 240}))
		apitest.WantError(t, f.API, http.StatusConflict, "count_outdated", f.post(cashCounts, apigen.CashCountInput{Counted: 240, PreviousId: &first.Id}))
		apitest.WantError(t, f.API, http.StatusConflict, "count_outdated", f.post(cashCounts, apigen.CashCountInput{Counted: 240, PreviousId: &first.Id, Replace: &replace}))
		if n := len(f.cashCounts(t).Counts); n != 2 {
			t.Errorf("不能多出紀錄：%d", n)
		}
	})
}

// 結帳與作廢在等門市的鎖時，另一台裝置先完成清點：這筆錢要算在下一次，不能兩次都沒算到。
func TestCashCountWhileCheckingOut(t *testing.T) {
	t.Parallel()
	f := setup(t)
	paid, _ := f.dineAndPay(t, 2, cash(120))
	visit := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))

	for name, c := range map[string]struct {
		waiting  apitest.Request
		status   int
		received int
	}{
		"結帳": {f.post(visit+"/checkout", cash(60)), http.StatusCreated, 60},
		"作廢": {f.void(paid, "1", good), http.StatusNoContent, -120},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			tx, err := f.DB.Admin.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx) //nolint:errcheck // 已經提交時沒有作用
			if _, err := tx.Exec(ctx, "SELECT 1 FROM locations WHERE slug = 'main' FOR UPDATE"); err != nil {
				t.Fatal(err)
			}
			done := make(chan int, 1)
			go func() { done <- f.Do(t, c.waiting).Code }()
			f.WaitUntilBlocked(t, done)
			if _, err := tx.Exec(ctx, `INSERT INTO cash_counts (brand_id, location_id, since, opening, received, counted, closing, counted_by)
				SELECT brand_id, id, now(), 0, 0, 0, 0, '別台' FROM locations WHERE slug = 'main'`); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if got := <-done; got != c.status {
				t.Fatalf("預期 %d，收到 %d", c.status, got)
			}
			if got := f.count(t, 1000, false).Received; got != c.received {
				t.Errorf("這段時間應該收了 %d：%d", c.received, got)
			}
		})
	}
}

func TestCashCountRecords(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.setCashFloat(t, 500)
	id := f.count(t, 450, false).Id
	note := func(id uuid.UUID, text string) apitest.Request {
		return apitest.Request{Method: "PUT", Path: cashCounts + "/" + id.String() + "/note", Operator: f.operator, Body: apigen.CashCountNote{Note: text}}
	}

	t.Run("可以事後補備註，後台也看得到", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, note(id, "找錯 $50"))
		got := apitest.Want[apigen.CashCounts](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: cashCounts, As: amy})
		if len(got.Counts) != 1 || got.Counts[0].Note != "找錯 $50" || got.Float != 500 {
			t.Errorf("紀錄不正確：%+v", got)
		}
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", note(uuid.New(), "x"))
	})

	t.Run("店員不能改零用金，後台不能清點", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized",
			apitest.Request{Method: "PUT", Path: main + "/cash-float", Operator: f.operator, Body: apigen.CashFloat{Amount: 0}})
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized",
			apitest.Request{Method: "POST", Path: cashCounts, As: amy, Body: apigen.CashCountInput{Counted: 1, PreviousId: &id}})
	})

	t.Run("金額不能是負數", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", f.post(cashCounts, apigen.CashCountInput{Counted: -1, PreviousId: &id}))
	})

	t.Run("留下操作紀錄", func(t *testing.T) {
		if who, difference := f.auditDetail(t, "cash_counted", "difference"); who != "小陳" || difference != "-50" {
			t.Errorf("清點的紀錄不正確：%s %s", who, difference)
		}
		if n := f.auditCount(t, "cash_float_set"); n != 1 {
			t.Errorf("零用金的紀錄應該有 1 筆：%d", n)
		}
	})
}
