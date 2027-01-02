package offline_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// record 是 ago 之前由小陳在離線收銀機上做的事。
func record(ago time.Duration) apigen.OfflineRecordInput {
	now := time.Now()
	return apigen.OfflineRecordInput{Id: uuid.New(), At: now.Add(-ago), SentAt: now, Operator: "小陳"}
}

func (f fixture) upload(r apigen.OfflineRecordInput) apitest.Request {
	return apitest.Request{Method: "POST", Path: "/device/offline-records", Device: f.device, Body: r}
}

// send 上傳並確認對不上的原因，空字串是沒有問題。
func (f fixture) send(t *testing.T, issue apigen.OfflineIssue, r apigen.OfflineRecordInput) uuid.UUID {
	t.Helper()
	res := apitest.Want[apigen.OfflineRecordResult](t, f.API, http.StatusOK, f.upload(r))
	var got apigen.OfflineIssue
	if res.Issue != nil {
		got = *res.Issue
	}
	if got != issue {
		t.Errorf("對不上的原因：預期 %q，收到 %q", issue, got)
	}
	return r.Id
}

func seatRecord(ago time.Duration, tables ...uuid.UUID) apigen.OfflineRecordInput {
	r := record(ago)
	r.Seat = &apigen.OfflineSeat{TableIds: tables, PartySize: 2, ServiceChargePercent: 10}
	return r
}

func (f fixture) soupLine(price, quantity int) apigen.OfflineLine {
	return apigen.OfflineLine{
		Id: uuid.Must(uuid.NewV7()), ItemId: f.soup, Name: "貢丸湯", UnitPrice: price, Quantity: quantity,
		Options: []apigen.OrderItemOption{}, Parts: []apigen.OfflinePart{},
	}
}

func orderRecord(ago time.Duration, visit uuid.UUID, lines ...apigen.OfflineLine) apigen.OfflineRecordInput {
	r := record(ago)
	r.Order = &apigen.OfflineOrder{VisitId: &visit, Lines: lines}
	return r
}

func takeoutRecord(ago time.Duration, name string, lines ...apigen.OfflineLine) apigen.OfflineRecordInput {
	r := record(ago)
	r.Order = &apigen.OfflineOrder{CustomerName: &name, Lines: lines}
	return r
}

func payRecord(ago time.Duration, visit uuid.UUID, total, serviceCharge int) apigen.OfflineRecordInput {
	r := record(ago)
	r.Pay = &apigen.OfflinePayment{VisitId: &visit, Total: total, ServiceCharge: serviceCharge}
	return r
}

func closeRecord(ago time.Duration, visit uuid.UUID) apigen.OfflineRecordInput {
	r := record(ago)
	r.Close = &apigen.OfflineSubject{VisitId: &visit}
	return r
}

func (f fixture) visit(t *testing.T, id uuid.UUID) apigen.Visit {
	t.Helper()
	return apitest.Want[apigen.Visit](t, f.API, http.StatusOK, f.as("GET", visitPath(id), nil))
}

func (f fixture) bills(t *testing.T, date string) apigen.ListBills200JSONResponse {
	t.Helper()
	return apitest.Want[apigen.ListBills200JSONResponse](t, f.API, http.StatusOK, f.as("GET", main+"/bills?date="+date, nil))
}

func taipei(at time.Time) string {
	return at.In(time.FixedZone("Asia/Taipei", 8*60*60)).Format("2006-01-02")
}

func (f fixture) scan(t *testing.T, into any, query string, args ...any) {
	t.Helper()
	if err := f.DB.Admin.QueryRow(t.Context(), query, args...).Scan(into); err != nil {
		t.Fatal(err)
	}
}

func near(a, b time.Time) bool { return a.Sub(b).Abs() < 5*time.Second }

func TestUploadOfflineRecords(t *testing.T) {
	f := setup(t)

	t.Run("入座、點餐、收現金、離席依序上傳，和平常一樣有來客、訂單與帳單", func(t *testing.T) {
		visit := f.send(t, "", seatRecord(time.Hour, f.a1))
		noodle := apigen.OfflineLine{
			Id: uuid.Must(uuid.NewV7()), ItemId: f.noodle, Name: "牛肉麵", UnitPrice: 190, Quantity: 2, Note: "不要蔥",
			Options: []apigen.OrderItemOption{{Group: "辣度", Name: "加辣", PriceDelta: 10}}, Parts: []apigen.OfflinePart{},
		}
		f.send(t, "", orderRecord(50*time.Minute, visit, noodle, f.soupLine(50, 1)))
		v := f.visit(t, visit)
		if len(v.Tables) != 1 || v.Tables[0] != "A1" || v.PartySize != 2 || !near(v.SeatedAt, time.Now().Add(-time.Hour)) || v.Charges.Total != 473 {
			t.Errorf("來客不正確：%+v", v)
		}
		o := v.Orders[0]
		if o.PlacedBy == nil || *o.PlacedBy != "小陳" || !near(o.CreatedAt, time.Now().Add(-50*time.Minute)) || o.Number == 0 {
			t.Errorf("訂單不正確：%+v", o)
		}
		if i := o.Items[0]; i.Id != noodle.Id || i.ServedQuantity != 2 || i.Note != "不要蔥" || len(i.Options) != 1 {
			t.Errorf("品項應該已經上完：%+v", i)
		}

		bill := f.send(t, "", payRecord(10*time.Minute, visit, 473, 43))
		f.send(t, "", closeRecord(5*time.Minute, visit))
		if v := f.visit(t, visit); !v.Paid || v.LeftAt == nil || !near(*v.LeftAt, time.Now().Add(-5*time.Minute)) {
			t.Errorf("應該已經結帳並離席：%+v", v)
		}
		for _, b := range f.bills(t, taipei(time.Now().Add(-10*time.Minute))).Bills {
			if b.Id != bill {
				continue
			}
			if b.Total != 473 || b.ServiceCharge != 43 || b.Method != apigen.PaymentMethodCash || *b.Cashier != "小陳" || !near(*b.ReceivedAt, time.Now().Add(-10*time.Minute)) {
				t.Errorf("帳單不正確：%+v", b)
			}
			return
		}
		t.Error("找不到帳單")
	})

	t.Run("同一筆再傳一次或同時傳兩次，只成立一次", func(t *testing.T) {
		seat := seatRecord(time.Minute, f.a2)
		for _, code := range f.Together(t, "locations", f.upload(seat), f.upload(seat)) {
			if code != http.StatusOK {
				t.Errorf("兩次都應該成功，收到 %d", code)
			}
		}
		for _, r := range []apigen.OfflineRecordInput{
			orderRecord(time.Minute, seat.Id, f.soupLine(50, 1)), payRecord(time.Minute, seat.Id, 55, 5), closeRecord(time.Minute, seat.Id),
		} {
			f.send(t, "", r)
			f.send(t, "", r)
		}
		var n int
		f.scan(t, &n, "SELECT (SELECT count(*) FROM orders WHERE visit_id = $1) + (SELECT count(*) FROM bills WHERE visit_id = $1)", seat.Id)
		if n != 2 {
			t.Errorf("應該剛好一張訂單、一張帳單，共 %d", n)
		}
	})

	t.Run("離線期間改價、售完或刪除，照離線時的內容與價格成立", func(t *testing.T) {
		visit := f.send(t, "", seatRecord(time.Minute, f.a2))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.as("DELETE", brand+"/menu/items/"+f.soup.String(), nil))
		f.send(t, "", orderRecord(time.Minute, visit, f.soupLine(45, 2)))
		f.send(t, "", payRecord(time.Minute, visit, 99, 9))
		f.send(t, "", closeRecord(time.Minute, visit))
	})

	t.Run("套餐與裡面的每一道都算已上菜，取消時一起取消", func(t *testing.T) {
		visit := f.send(t, "", seatRecord(time.Minute, f.a2))
		set := f.soupLine(200, 3)
		set.Name, set.Parts = "雙人套餐", []apigen.OfflinePart{{ItemId: f.noodle, Name: "牛肉麵", Options: []apigen.OrderItemOption{}}}
		f.send(t, "", orderRecord(time.Minute, visit, set))
		cancel := record(time.Minute)
		cancel.Cancel = &apigen.OfflineCancel{LineId: set.Id, Quantity: 1}
		f.send(t, "", cancel)
		f.send(t, "", cancel)
		i := f.visit(t, visit).Orders[0].Items[0]
		if i.ServedQuantity != 2 || i.CancelledQuantity != 1 || i.Parts[0].ServedQuantity != 2 || i.Parts[0].CancelledQuantity != 1 {
			t.Errorf("取消之後的份數不正確：%+v", i)
		}
		var actor string
		f.scan(t, &actor, "SELECT actor_name FROM audit_logs WHERE action = 'order_item_cancelled'")
		if actor != "小陳（離線）" {
			t.Errorf("操作紀錄應該寫明是離線時做的：%s", actor)
		}
		cancel.Id, cancel.Cancel.Quantity = uuid.New(), 3
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "quantity_exceeded", f.upload(cancel))
		f.send(t, "", payRecord(time.Minute, visit, 440, 40))
		f.send(t, "", closeRecord(time.Minute, visit))
	})

	t.Run("外帶收錢、拿走之後，廚房與叫號都不會出現", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.as("PUT", main+"/pickup-board", apigen.PickupBoardSetting{Enabled: true}))
		order := f.send(t, "", takeoutRecord(time.Minute, "林", f.soupLine(50, 1)))
		pay := record(time.Minute)
		pay.Pay = &apigen.OfflinePayment{OrderId: &order, Total: 50}
		f.send(t, "", pay)
		picked := record(time.Minute)
		picked.Close = &apigen.OfflineSubject{OrderId: &order}
		f.send(t, "", picked)
		if got := apitest.Want[apigen.ListOrders200JSONResponse](t, f.API, http.StatusOK, f.as("GET", main+"/orders", nil)).Orders; len(got) != 0 {
			t.Errorf("不應該再出現：%+v", got)
		}
	})

	t.Run("斷網前的外帶離線時收錢並拿走，廚房不會再做一次", func(t *testing.T) {
		order := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(main+"/orders", apigen.TakeoutOrderInput{
			CustomerName: "王", RequestId: uuid.New(), ExpectedTotal: 180, Items: []apigen.OrderLineInput{line(f.noodle, 1)},
		})).Id
		pay, picked := record(time.Minute), record(time.Minute)
		pay.Pay = &apigen.OfflinePayment{OrderId: &order, Total: 180}
		picked.Close = &apigen.OfflineSubject{OrderId: &order}
		f.send(t, "", pay)
		f.send(t, "", picked)
		if got := apitest.Want[apigen.ListOrders200JSONResponse](t, f.API, http.StatusOK, f.as("GET", main+"/orders", nil)).Orders; len(got) != 0 {
			t.Errorf("不應該再出現：%+v", got)
		}
	})
}

func TestUploadMismatches(t *testing.T) {
	f := setup(t)
	checkout := func(t *testing.T, visit uuid.UUID, total int) {
		t.Helper()
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visitPath(visit)+"/checkout", apigen.CheckoutInput{ExpectedTotal: total, Method: apigen.CheckoutInputMethodCard}))
	}
	due := func(t *testing.T, id uuid.UUID) (n int) {
		t.Helper()
		f.scan(t, &n, "SELECT due FROM offline_records WHERE id = $1", id)
		return n
	}

	t.Run("已經付過，現金不成立第二張帳單，點餐與取消也標出來", func(t *testing.T) {
		visit := f.seat(t, f.a1)
		f.order(t, visit, 50, line(f.soup, 1))
		soup := f.soupLine(50, 1)
		f.send(t, "", orderRecord(time.Minute, visit, soup))
		checkout(t, visit, 110)
		if id := f.send(t, apigen.OfflineAlreadyPaid, payRecord(time.Minute, visit, 110, 10)); due(t, id) != 110 {
			t.Error("應該記下應付金額")
		}
		cancel := record(time.Minute)
		cancel.Cancel = &apigen.OfflineCancel{LineId: soup.Id, Quantity: 1}
		f.send(t, apigen.OfflineAlreadyPaid, cancel)
		f.send(t, apigen.OfflineAlreadyPaid, orderRecord(time.Minute, visit, f.soupLine(50, 1)))
		if got := f.bills(t, taipei(time.Now())); got.Total != 110 || len(got.Bills) != 1 {
			t.Errorf("營業額不應該算兩次：%+v", got)
		}
		f.send(t, "", closeRecord(time.Minute, visit))
		f.send(t, apigen.OfflineVisitEnded, orderRecord(time.Minute, visit, f.soupLine(50, 1)))
		f.send(t, "", closeRecord(time.Minute, visit)) // 已經離席了，什麼都不用做
	})

	t.Run("收的錢和應付不同，照收到的成立帳單", func(t *testing.T) {
		visit := f.seat(t, f.a1)
		f.order(t, visit, 100, line(f.soup, 2)) // 離線收銀機只知道第一碗
		pay := f.send(t, apigen.OfflineAmountDiffers, payRecord(time.Minute, visit, 55, 5))
		if due(t, pay) != 110 || !f.visit(t, visit).Paid {
			t.Error("應該記下應付 110 元並算已結帳")
		}
		f.send(t, "", closeRecord(time.Minute, visit))
	})

	t.Run("還有沒付的就離席，來客留著，讓店員處理", func(t *testing.T) {
		visit := f.seat(t, f.a1)
		f.order(t, visit, 50, line(f.soup, 1))
		f.send(t, apigen.OfflineAmountDiffers, closeRecord(time.Minute, visit))
		if v := f.visit(t, visit); v.LeftAt != nil || len(v.Tables) != 1 {
			t.Errorf("不應該離席：%+v", v)
		}
		checkout(t, visit, 55)
		f.send(t, "", closeRecord(time.Minute, visit))
	})

	t.Run("桌子有別人、被訂走或剛移除，來客成立但沒有桌子，照樣點餐收錢", func(t *testing.T) {
		f.seat(t, f.a2)
		visit := f.send(t, apigen.OfflineTableTaken, seatRecord(time.Minute, f.a1, f.a2))
		if v := f.visit(t, visit); len(v.Tables) != 0 {
			t.Errorf("一張都不應該佔：%v", v.Tables)
		}
		var names []string
		f.scan(t, &names, "SELECT tables FROM offline_records WHERE id = $1", visit)
		if len(names) != 2 || names[0] != "A1" {
			t.Errorf("應該記下原本想坐的桌子：%v", names)
		}
		f.send(t, "", orderRecord(time.Minute, visit, f.soupLine(50, 1)))
		f.send(t, "", payRecord(time.Minute, visit, 55, 5))
		f.send(t, "", closeRecord(time.Minute, visit))

		// 別組客人剛剛才離開，時間重疊。
		visit = f.seat(t, f.a1)
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visitPath(visit)+"/end", nil))
		f.send(t, apigen.OfflineTableTaken, seatRecord(time.Minute, f.a1))
	})

	t.Run("拆帳還沒有人付就取消拆帳，付過一份就是已經付過", func(t *testing.T) {
		visit := f.seat(t, f.a1)
		f.order(t, visit, 100, line(f.soup, 2))
		parts := 2
		split := f.post(visitPath(visit)+"/split", apigen.SplitInput{ExpectedTotal: 110, Parts: &parts})
		split.Method = "PUT"
		apitest.Want[any](t, f.API, http.StatusNoContent, split)
		f.send(t, "", payRecord(time.Minute, visit, 110, 10))
		if v := f.visit(t, visit); !v.Paid || len(v.Shares) != 0 {
			t.Errorf("應該整桌付清：%+v", v)
		}
		f.send(t, "", closeRecord(time.Minute, visit))

		visit = f.seat(t, f.a1)
		f.order(t, visit, 100, line(f.soup, 2))
		split.Path = visitPath(visit) + "/split"
		apitest.Want[any](t, f.API, http.StatusNoContent, split)
		share := f.visit(t, visit).Shares[0]
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visitPath(visit)+"/split/"+share.Id.String()+"/checkout",
			apigen.CheckoutInput{ExpectedTotal: share.Total, Method: apigen.CheckoutInputMethodCash}))
		f.send(t, apigen.OfflineAlreadyPaid, payRecord(time.Minute, visit, 110, 10))
	})
}

func TestUploadTiming(t *testing.T) {
	f := setup(t)
	t.Run("超過七天才恢復，仍然算在收錢的那一天，現金算在下一次清點", func(t *testing.T) {
		const ago = 10 * 24 * time.Hour
		visit := f.send(t, "", seatRecord(ago, f.a1))
		f.send(t, "", orderRecord(ago, visit, f.soupLine(50, 1)))
		f.send(t, "", payRecord(ago, visit, 55, 5))
		if got := f.bills(t, taipei(time.Now().Add(-ago))); got.Total != 55 {
			t.Errorf("應該算在十天前：%+v", got)
		}
		var recent bool
		f.scan(t, &recent, "SELECT paid_at > now() - interval '1 minute' FROM bills WHERE visit_id = $1", visit)
		if !recent {
			t.Error("清點要用補傳的時間，才會算在下一次")
		}
		f.send(t, "", closeRecord(ago, visit))
	})

	t.Run("平板的時鐘快了一小時，帳單不會是未來的時間", func(t *testing.T) {
		visit := f.send(t, "", seatRecord(time.Minute, f.a2))
		f.send(t, "", orderRecord(time.Minute, visit, f.soupLine(50, 1)))
		pay := payRecord(time.Minute, visit, 55, 5)
		pay.At, pay.SentAt = pay.At.Add(time.Hour), pay.SentAt.Add(time.Hour)
		f.send(t, "", pay)
		var at time.Time
		f.scan(t, &at, "SELECT received_at FROM bills WHERE id = $1", pay.Id)
		if !near(at, time.Now().Add(-time.Minute)) {
			t.Errorf("時間沒有修正：%v", at)
		}
	})
}

func TestUploadRefused(t *testing.T) {
	f := setup(t)
	visit := f.seat(t, f.a1)

	t.Run("內容不完整", func(t *testing.T) {
		both := seatRecord(0, f.a2)
		both.Close = &apigen.OfflineSubject{VisitId: &visit}
		neither := record(0)
		neither.Close = &apigen.OfflineSubject{}
		for name, r := range map[string]apigen.OfflineRecordInput{
			"沒有動作": record(0), "兩種動作": both, "沒有對象": neither, "沒有收錢也沒有折扣": payRecord(0, visit, 0, 0), "服務費比合計多": payRecord(0, visit, 10, 20),
		} {
			res := f.Do(t, f.upload(r))
			if res.Code != http.StatusUnprocessableEntity {
				t.Errorf("%s：預期 422，收到 %d", name, res.Code)
			}
		}
	})

	t.Run("別家門市的來客、桌子與訂單", func(t *testing.T) {
		f.Subscribe(t, "sushi-go", amy)
		apitest.Want[any](t, f.API, http.StatusCreated, f.as("POST", brand+"/locations", apigen.Location{Slug: "taipei", Name: "台北店"}))
		const taipei = brand + "/locations/taipei"
		table := f.AddTable(t, taipei, amy, "B1", 4)
		there := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.as("POST", taipei+"/visits", apigen.SeatInput{PartySize: 2, TableIds: []uuid.UUID{table}})).Id
		unknown := record(0)
		id := uuid.New()
		unknown.Pay = &apigen.OfflinePayment{OrderId: &id, Total: 10}
		for _, r := range []apigen.OfflineRecordInput{
			seatRecord(0, table), orderRecord(0, there, f.soupLine(50, 1)), payRecord(0, there, 50, 0), closeRecord(0, there), unknown,
		} {
			apitest.WantError(t, f.API, http.StatusNotFound, "not_found", f.upload(r))
		}
	})

	t.Run("平常點的品項不能用離線的方式取消", func(t *testing.T) {
		f.order(t, visit, 50, line(f.soup, 1))
		cancel := record(0)
		cancel.Cancel = &apigen.OfflineCancel{LineId: f.visit(t, visit).Orders[0].Items[0].Id, Quantity: 1}
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", f.upload(cancel))
	})

	t.Run("LINE Pay 正在扣款時稍後再傳", func(t *testing.T) {
		account := uuid.New()
		for _, q := range []string{
			"INSERT INTO line_pay_accounts (id, brand_id, location_id, channel_id, channel_secret) SELECT $1, brand_id, location_id, '1', 'x' FROM visits WHERE id = $2",
			"INSERT INTO line_payments (id, brand_id, location_id, account_id, visit_id, token_hash, transaction_id, total, status) SELECT $1, brand_id, location_id, $1, id, 'x', 1, 55, 'confirming' FROM visits WHERE id = $2",
		} {
			if _, err := f.DB.Admin.Exec(t.Context(), q, account, visit); err != nil {
				t.Fatal(err)
			}
		}
		pay := payRecord(0, visit, 55, 5)
		apitest.WantError(t, f.API, http.StatusConflict, "payment_in_progress", f.upload(pay))
		if _, err := f.DB.Admin.Exec(t.Context(), "DELETE FROM line_payments"); err != nil {
			t.Fatal(err)
		}
		f.send(t, "", pay)
	})

	t.Run("改用別台之後，原本那一台仍然可以上傳", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, f.choose(nil))
		f.send(t, "", closeRecord(0, visit))
	})

	t.Run("品牌停用時拒絕，撤銷的裝置要重新綁定", func(t *testing.T) {
		if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE brands SET suspended_at = now()"); err != nil {
			t.Fatal(err)
		}
		apitest.WantError(t, f.API, http.StatusForbidden, "brand_suspended", f.upload(seatRecord(0, f.a2)))
		if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE brands SET suspended_at = NULL"); err != nil {
			t.Fatal(err)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, f.as("DELETE", main+"/devices/"+f.deviceID.String(), nil))
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", f.upload(seatRecord(0, f.a2)))
	})
}
