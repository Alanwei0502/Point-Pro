package bill_test

import (
	"bytes"
	"net/http"
	"path"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
	"github.com/Alanwei0502/takotable/apps/api/internal/devlinepay"
)

func (f fixture) setLinePay(channel, secret string) apitest.Request {
	return apitest.Request{Method: "PUT", Path: main + "/line-pay", As: amy, Body: apigen.LinePayInput{ChannelId: channel, ChannelSecret: secret}}
}

// table 是一桌點了一份鮭魚（60 元）的客人。
type table struct {
	visit string // API 路徑
	qr    string // 點餐 token
}

func (f fixture) dine(t *testing.T) table {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusNoContent, f.setLinePay(devlinepay.ChannelID, devlinepay.ChannelSecret))
	v := table{visit: f.seat(t)}
	v.qr = path.Base(apitest.Want[apigen.OrderLink](t, f.API, http.StatusCreated, f.post(v.visit+"/order-link", nil)).Url)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(v.visit+"/orders", f.order(1)))
	return v
}

func guest(target string, body any) apitest.Request {
	return apitest.Request{Method: "POST", Path: target, Body: body}
}

func (v table) pay(total int) apitest.Request {
	return guest("/visits/pay", apigen.GuestPayInput{Token: v.qr, ExpectedTotal: total})
}

// start 建立付款，回傳顧客回來時網址裡的 token。
func (f fixture) start(t *testing.T, r apitest.Request) (token string, transactionID int64) {
	t.Helper()
	link := apitest.Want[apigen.PaymentLink](t, f.API, http.StatusCreated, r).Url
	id, err := strconv.ParseInt(path.Base(link), 10, 64)
	if err != nil {
		t.Fatalf("付款網址不正確：%s", link)
	}
	return path.Base(f.LinePay.ConfirmURL(id)), id
}

func (f fixture) confirm(t *testing.T, token string) apigen.LinePaymentStatus {
	t.Helper()
	return apitest.Want[apigen.GuestPayment](t, f.API, http.StatusOK, guest("/payments/confirm", apigen.PaymentToken{Token: token})).Status
}

func (f fixture) status(t *testing.T, token string) apigen.LinePaymentStatus {
	t.Helper()
	return apitest.Want[apigen.GuestPayment](t, f.API, http.StatusOK, guest("/payments/lookup", apigen.PaymentToken{Token: token})).Status
}

func (f fixture) settle(t *testing.T) {
	t.Helper()
	if err := f.Payments.Settle(t.Context(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func wantStatus(t *testing.T, got, want apigen.LinePaymentStatus) {
	t.Helper()
	if got != want {
		t.Fatalf("付款狀態預期 %s，收到 %s", want, got)
	}
}

func TestGuestPaysByLinePay(t *testing.T) {
	t.Parallel()
	f := setup(t)
	v := f.dine(t)
	apitest.WantError(t, f.API, http.StatusConflict, "total_changed", v.pay(50))
	token, id := f.start(t, v.pay(60))
	wantStatus(t, f.status(t, token), apigen.Pending)

	// 還沒授權就回來：沒有扣款，之後仍然可以繼續付。
	wantStatus(t, f.confirm(t, token), apigen.Pending)
	f.LinePay.Authorize(id)
	wantStatus(t, f.confirm(t, token), apigen.Paid)
	wantStatus(t, f.confirm(t, token), apigen.Paid) // 重新整理頁面
	if _, charged, _ := f.LinePay.Last(); !charged {
		t.Fatal("LINE Pay 應該已經扣款")
	}

	seen := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: v.visit, Operator: f.operator})
	if !seen.Paid || !seen.Orders[0].Paid {
		t.Errorf("來客與訂單都應該是已結帳：%+v", seen)
	}

	day := f.bills(t)
	if len(day.Bills) != 1 || day.Total != 60 || day.Bills[0].Method != apigen.PaymentMethodLinePay || day.Bills[0].Cashier != nil {
		t.Fatalf("帳單不正確：%+v", day)
	}
	apitest.WantError(t, f.API, http.StatusConflict, "already_paid", f.post(v.visit+"/orders", f.order(1)))
	apitest.WantError(t, f.API, http.StatusConflict, "already_paid", v.pay(60))

	// 作廢後自動退款，而且可以重新結帳。
	void := f.post(main+"/bills/"+day.Bills[0].Id.String()+"/void", apigen.PinCredential{EmployeeNumber: "1", Pin: good})
	apitest.Want[any](t, f.API, http.StatusNoContent, void)
	if _, _, refunded := f.LinePay.Last(); !refunded {
		t.Error("LINE Pay 應該已經退款")
	}
	wantStatus(t, f.status(t, token), apigen.Refunded)
	if b := f.bills(t).Bills[0]; b.VoidedAt == nil || b.Refunding {
		t.Errorf("帳單應該已作廢且退款完成：%+v", b)
	}
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(v.visit+"/checkout", cash(60)))
}

// 授權之後金額變了或已經用現金付清：不能扣款。
func TestLinePayNotChargedWhenOutdated(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(f fixture, v table) apitest.Request{
		"又加點":    func(f fixture, v table) apitest.Request { return f.post(v.visit+"/orders", f.order(1)) },
		"已經付了現金": func(f fixture, v table) apitest.Request { return f.post(v.visit+"/checkout", cash(60)) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			v := f.dine(t)
			token, id := f.start(t, v.pay(60))
			f.LinePay.Authorize(id)
			apitest.Want[any](t, f.API, http.StatusCreated, change(f, v))
			wantStatus(t, f.confirm(t, token), apigen.Failed)
			if _, charged, _ := f.LinePay.Last(); charged {
				t.Error("不應該扣款")
			}
		})
	}
}

func TestLinePayUnknownResult(t *testing.T) {
	t.Parallel()
	t.Run("扣款成功但回應遺失", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		v := f.dine(t)
		token, id := f.start(t, v.pay(60))
		f.LinePay.Authorize(id)
		f.LinePay.LoseResponses(1)
		wantStatus(t, f.confirm(t, token), apigen.Paid) // 查詢狀態後知道已經扣款
	})

	t.Run("連狀態也查不到", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		v := f.dine(t)
		token, id := f.start(t, v.pay(60))
		f.LinePay.Authorize(id)
		f.LinePay.LoseResponses(2)
		wantStatus(t, f.confirm(t, token), apigen.Confirming)

		// 不知道有沒有扣款時，不能改金額、收現金或離席。
		for _, r := range []apitest.Request{
			f.post(v.visit+"/orders", f.order(1)),
			f.post(v.visit+"/checkout", cash(60)),
			f.post(v.visit+"/end", nil),
			v.pay(60),
		} {
			apitest.WantError(t, f.API, http.StatusConflict, "payment_in_progress", r)
		}
		f.settle(t)
		wantStatus(t, f.status(t, token), apigen.Paid)
		f.settle(t) // 沒有事要做
		if day := f.bills(t); len(day.Bills) != 1 || day.Total != 60 {
			t.Errorf("應該剛好有一張帳單：%+v", day)
		}
	})

	t.Run("扣款的請求沒有送到", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		v := f.dine(t)
		token, id := f.start(t, v.pay(60))
		f.LinePay.Authorize(id)
		f.LinePay.DropRequests(1)
		wantStatus(t, f.confirm(t, token), apigen.Confirming)
		f.settle(t)
		wantStatus(t, f.status(t, token), apigen.Paid)
	})

	t.Run("顧客取消", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		v := f.dine(t)
		token, id := f.start(t, v.pay(60))
		f.LinePay.Cancel(id)
		wantStatus(t, f.confirm(t, token), apigen.Failed)
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(v.visit+"/checkout", cash(60)))
	})
}

func TestLinePayConfirmedOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	v := f.dine(t)
	token, id := f.start(t, v.pay(60))
	f.LinePay.Authorize(id)
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if code := f.Do(t, guest("/payments/confirm", apigen.PaymentToken{Token: token})).Code; code != http.StatusOK {
				t.Errorf("同時確認時收到 %d", code)
			}
		})
	}
	wg.Wait()
	wantStatus(t, f.status(t, token), apigen.Paid)
	if day := f.bills(t); len(day.Bills) != 1 {
		t.Errorf("應該只有一張帳單：%+v", day)
	}
}

// 外帶由門市產生付款網址。退款失敗會重試；換了商家帳戶，之前的付款仍然退回原本的帳戶。
func TestTakeoutLinePayRefundIsRetried(t *testing.T) {
	t.Parallel()
	f := setup(t)
	apitest.Want[any](t, f.API, http.StatusNoContent, f.setLinePay(devlinepay.ChannelID, devlinepay.ChannelSecret))
	o := f.order(2)
	order := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(main+"/orders", apigen.TakeoutOrderInput{
		CustomerName: "林小姐", RequestId: o.RequestId, ExpectedTotal: o.ExpectedTotal, Items: o.Items,
	})).Id
	token, id := f.start(t, f.post(main+"/orders/"+order.String()+"/line-pay", apigen.ExpectedTotalInput{ExpectedTotal: 120}))
	f.LinePay.Authorize(id)
	wantStatus(t, f.confirm(t, token), apigen.Paid)
	b := f.bills(t).Bills[0]
	if b.Cashier == nil || *b.Cashier != "小陳" {
		t.Errorf("收款的成員不正確：%+v", b)
	}

	apitest.Want[any](t, f.API, http.StatusNoContent, f.setLinePay("9999999999", "another"))
	f.LinePay.LoseResponses(1)
	apitest.Want[any](t, f.API, http.StatusNoContent, f.post(main+"/bills/"+b.Id.String()+"/void", apigen.PinCredential{EmployeeNumber: "1", Pin: good}))
	if b := f.bills(t).Bills[0]; b.VoidedAt == nil || !b.Refunding {
		t.Fatalf("帳單應該已作廢，退款處理中：%+v", b)
	}
	f.settle(t)
	wantStatus(t, f.status(t, token), apigen.Refunded)
}

func TestLinePaySettings(t *testing.T) {
	t.Parallel()
	f := setup(t)
	get := apitest.Request{Method: "GET", Path: main + "/line-pay", As: amy}
	visit := f.seat(t)
	qr := path.Base(apitest.Want[apigen.OrderLink](t, f.API, http.StatusCreated, f.post(visit+"/order-link", nil)).Url)
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
	v := table{visit: visit, qr: qr}
	offered := func() bool {
		return apitest.Want[apigen.GuestVisit](t, f.API, http.StatusOK, guest("/visits/lookup", apigen.VisitToken{Token: qr})).LinePay
	}

	if offered() || apitest.Want[apigen.LinePaySettings](t, f.API, http.StatusOK, get).Enabled {
		t.Error("還沒設定時不應該提供 LINE Pay")
	}
	apitest.WantError(t, f.API, http.StatusConflict, "line_pay_unavailable", v.pay(60))

	// 密鑰錯誤時 LINE Pay 會拒絕；重新輸入正確的就好。
	apitest.Want[any](t, f.API, http.StatusNoContent, f.setLinePay(devlinepay.ChannelID, "wrong"))
	apitest.WantError(t, f.API, http.StatusConflict, "line_pay_failed", v.pay(60))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.setLinePay(devlinepay.ChannelID, devlinepay.ChannelSecret))
	apitest.Want[any](t, f.API, http.StatusCreated, v.pay(60))
	if !offered() {
		t.Error("設定之後應該提供 LINE Pay")
	}

	rec := f.Do(t, get)
	if !bytes.Contains(rec.Body.Bytes(), []byte(devlinepay.ChannelID)) || bytes.Contains(rec.Body.Bytes(), []byte("ecret")) {
		t.Errorf("設定應該有 channel ID、沒有密鑰：%s", rec.Body)
	}
	var stored []byte
	if err := f.DB.Admin.QueryRow(t.Context(), "SELECT channel_secret FROM line_pay_accounts WHERE removed_at IS NULL").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored, []byte(devlinepay.ChannelSecret)) {
		t.Error("密鑰沒有加密")
	}

	// 店員不能改收款設定。
	staff := f.setLinePay(devlinepay.ChannelID, "x")
	staff.As, staff.Operator = "", f.operator
	apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", staff)

	remove := apitest.Request{Method: "DELETE", Path: main + "/line-pay", As: amy}
	apitest.Want[any](t, f.API, http.StatusNoContent, remove)
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", remove)
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", guest("/payments/lookup", apigen.PaymentToken{Token: uuid.NewString()}))
}
