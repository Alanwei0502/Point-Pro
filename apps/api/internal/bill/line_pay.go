package bill

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/order"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/linepay"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/secretbox"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/token"
	"github.com/Alanwei0502/takotable/apps/api/internal/takeout"
)

// Gateway 是線上金流的 port，由 platform/linepay 實作（ADR-0002）。
type Gateway interface {
	Request(ctx context.Context, a linepay.Account, p linepay.Payment) (transactionID int64, paymentURL string, err error)
	Confirm(ctx context.Context, a linepay.Account, transactionID int64, amount int) error
	Check(ctx context.Context, a linepay.Account, transactionID int64) (linepay.State, error)
	Refund(ctx context.Context, a linepay.Account, transactionID int64) error
}

// LinePay 處理一筆付款從建立、扣款到退款的流程。
//
// 呼叫 LINE Pay 可能要等幾十秒，所以絕對不在資料庫交易裡呼叫，否則會一直鎖住門市。
// 每一步都先把「正在做什麼」寫進資料庫再呼叫，結果不明時由 SettleLoop 接手。
type LinePay struct {
	db      database.Beginner
	gateway Gateway
	secrets *secretbox.Box
	siteURL url.URL
	logger  *slog.Logger
}

// NewLinePay 建立 LinePay。
func NewLinePay(db database.Beginner, gateway Gateway, secrets *secretbox.Box, siteURL url.URL, logger *slog.Logger) *LinePay {
	return &LinePay{db: db, gateway: gateway, secrets: secrets, siteURL: siteURL, logger: logger}
}

var unsettled, _ = otel.Meter("bill").Int64Gauge("takotable.line_pay.unsettled",
	metric.WithDescription("LINE Pay payments and refunds waiting for a result"))

// inBrand 是能進入品牌交易的函式。顧客與成員的入口不同，付款流程相同。
type inBrand func(fn func(tx pgx.Tx, p payer) error) error

// payer 是誰在哪裡、要付什麼。
type payer struct {
	brandID, locationID                uuid.UUID
	brandSlug, brandName, locationName string
	cashier                            *string // 顧客自己付款時是 nil
	subject                            subject
}

// start 向 LINE Pay 建立付款，回傳給顧客的付款網址。這時還沒有扣款。
func (l *LinePay) start(ctx context.Context, enter inBrand, expectedTotal int) (string, error) {
	var p payer
	var account dbgen.GetLinePayAccountRow
	err := enter(func(tx pgx.Tx, who payer) (err error) {
		p = who
		c, err := payable(ctx, tx, p.locationID, p.subject, expectedTotal)
		if err != nil {
			return err
		}
		if c.Total == 0 { // 折到 0 元的由店員結帳，沒有錢可以扣
			return errNothingToPay
		}
		account, err = dbgen.New(tx).GetLinePayAccount(ctx, p.locationID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apierr.Conflict("line_pay_unavailable", "LINE Pay is not available at this location")
		}
		return err
	})
	if err != nil {
		return "", err
	}
	secret, err := l.secrets.Open(account.ChannelSecret, p.locationID[:])
	if err != nil {
		return "", err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("產生付款 ID 失敗：%w", err)
	}
	tok, hash := token.New(p.brandID)
	back := l.siteURL
	back.Host = p.brandSlug + "." + back.Host
	back = *back.JoinPath("pay", tok)
	cancelled := back
	cancelled.RawQuery = "cancelled=1"
	transactionID, paymentURL, err := l.gateway.Request(ctx, linepay.Account{ChannelID: account.ChannelID, ChannelSecret: secret}, linepay.Payment{
		OrderID: id.String(), Amount: expectedTotal, Name: p.brandName + " " + p.locationName,
		ConfirmURL: back.String(), CancelURL: cancelled.String(),
	})
	if err != nil {
		l.logger.ErrorContext(ctx, "line pay request failed", "location", p.locationID, "error", err)
		return "", apierr.Conflict("line_pay_failed", "LINE Pay did not accept the payment")
	}
	// 如果這裡失敗，LINE Pay 那筆付款沒有人會確認，過期後自動失效，不會扣款。
	return paymentURL, enter(func(tx pgx.Tx, _ payer) error {
		err := dbgen.New(tx).CreateLinePayment(ctx, dbgen.CreateLinePaymentParams{
			ID: id, BrandID: p.brandID, LocationID: p.locationID, AccountID: account.ID,
			VisitID: p.subject.visitID, OrderID: p.subject.orderID, TakeoutID: p.subject.takeoutID, TokenHash: hash,
			TransactionID: transactionID, Total: int32(expectedTotal), Cashier: p.cashier,
		})
		if err != nil {
			return fmt.Errorf("建立付款失敗：%w", err)
		}
		return nil
	})
}

// confirm 在顧客授權後扣款並建立帳單。重複呼叫不會重複扣款：只有 pending 才會往下走。
func (l *LinePay) confirm(ctx context.Context, brandID, id uuid.UUID) error {
	var p dbgen.GetLinePaymentRow
	proceed := false
	err := l.locked(ctx, brandID, id, func(tx pgx.Tx, row dbgen.GetLinePaymentRow) error {
		if p = row; p.LinePayment.Status != dbgen.LinePaymentStatusPending {
			return nil
		}
		next := dbgen.LinePaymentStatusConfirming
		// 付款期間顧客可能又加點，或店員已經收了現金。這時還沒扣款，直接放棄就好。
		_, err := payable(ctx, tx, p.LinePayment.LocationID, subjectOf(p), int(p.LinePayment.Total))
		var rejected *apierr.Error
		switch {
		case errors.As(err, &rejected):
			next = dbgen.LinePaymentStatusFailed
		case err != nil:
			return err
		default:
			proceed = true
		}
		return setStatus(ctx, tx, id, next, nil)
	})
	if err != nil || !proceed {
		return err
	}
	account, err := l.account(p)
	if err != nil {
		return err
	}
	// 顧客關掉網頁也要做完，不能跟著請求取消。
	ctx = context.WithoutCancel(ctx)
	err = l.gateway.Confirm(ctx, account, p.LinePayment.TransactionID, int(p.LinePayment.Total))
	if err == nil {
		return l.finish(ctx, brandID, id, linepay.Completed)
	}
	l.logger.WarnContext(ctx, "line pay confirm failed", "payment", id, "error", err)
	// 錯誤不代表沒有扣款，以 LINE Pay 記錄的狀態為準。
	return l.check(ctx, brandID, id, account, p.LinePayment.TransactionID)
}

// check 查詢 LINE Pay 的狀態並寫入結果。查不到就維持 confirming，之後再查。
func (l *LinePay) check(ctx context.Context, brandID, id uuid.UUID, a linepay.Account, transactionID int64) error {
	state, err := l.gateway.Check(ctx, a, transactionID)
	if err != nil {
		l.logger.WarnContext(ctx, "line pay check failed", "payment", id, "error", err)
		return nil
	}
	return l.finish(ctx, brandID, id, state)
}

// finish 依 LINE Pay 的狀態結束 confirming。
func (l *LinePay) finish(ctx context.Context, brandID, id uuid.UUID, state linepay.State) error {
	return l.locked(ctx, brandID, id, func(tx pgx.Tx, p dbgen.GetLinePaymentRow) error {
		if p.LinePayment.Status != dbgen.LinePaymentStatusConfirming {
			return nil // 另一個請求或 SettleLoop 已經處理完了
		}
		switch state {
		case linepay.Completed:
			s := subjectOf(p)
			if s.takeoutID != nil {
				orderID, err := takeout.Establish(ctx, tx, *s.takeoutID, time.Now())
				if err != nil {
					return err
				}
				s = subject{orderID: &orderID}
			}
			// confirming 期間不能改訂單、改折扣或離席，所以算出來的仍然是扣款的金額。
			c, err := charge(ctx, tx, p.LinePayment.LocationID, s)
			if err != nil {
				return err
			}
			billID, err := createBill(ctx, dbgen.New(tx), dbgen.CreateBillParams{
				BrandID: brandID, LocationID: p.LinePayment.LocationID, VisitID: s.visitID, OrderID: s.orderID,
				Method: dbgen.PaymentMethodLinePay, Cashier: p.LinePayment.Cashier,
			}, c)
			if err != nil {
				return err
			}
			return setStatus(ctx, tx, id, dbgen.LinePaymentStatusPaid, &billID)
		case linepay.Closed:
			return setStatus(ctx, tx, id, dbgen.LinePaymentStatusFailed, nil)
		case linepay.Waiting: // 顧客還沒授權就回來了，讓他可以繼續付款
			return setStatus(ctx, tx, id, dbgen.LinePaymentStatusPending, nil)
		default: // 已授權但扣款沒有成功，SettleLoop 會再試
			return nil
		}
	})
}

// refund 退還作廢帳單的款項。失敗時維持 refunding，由 SettleLoop 重試。
func (l *LinePay) refund(ctx context.Context, brandID, id uuid.UUID) error {
	var p dbgen.GetLinePaymentRow
	err := database.InBrand(ctx, l.db, brandID, func(tx pgx.Tx) (err error) {
		p, err = dbgen.New(tx).GetLinePayment(ctx, id)
		return err
	})
	if err != nil {
		return fmt.Errorf("查詢付款失敗：%w", err)
	}
	if p.LinePayment.Status != dbgen.LinePaymentStatusRefunding {
		return nil
	}
	account, err := l.account(p)
	if err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	if err := l.gateway.Refund(ctx, account, p.LinePayment.TransactionID); err != nil {
		return err
	}
	return l.locked(ctx, brandID, id, func(tx pgx.Tx, _ dbgen.GetLinePaymentRow) error {
		return setStatus(ctx, tx, id, dbgen.LinePaymentStatusRefunded, nil)
	})
}

// Settle 處理 staleBefore 之前就開始、結果還不確定的付款與退款。
func (l *LinePay) Settle(ctx context.Context, staleBefore time.Time) error {
	var rows []dbgen.UnsettledLinePaymentsRow
	err := pgx.BeginFunc(ctx, l.db, func(tx pgx.Tx) (err error) {
		rows, err = dbgen.New(tx).UnsettledLinePayments(ctx, staleBefore)
		return err
	})
	if err != nil {
		return fmt.Errorf("查詢未完成的付款失敗：%w", err)
	}
	// 正常是 0。持續大於 0 代表有顧客的付款或退款卡住了。
	unsettled.Record(ctx, int64(len(rows)))
	for _, r := range rows {
		if err := l.settle(ctx, r.BrandID, r.ID); err != nil {
			// 一筆失敗不影響其他筆，下一輪會再試。
			l.logger.ErrorContext(ctx, "settle line payment failed", "payment", r.ID, "error", err)
		}
	}
	return nil
}

func (l *LinePay) settle(ctx context.Context, brandID, id uuid.UUID) error {
	var p dbgen.GetLinePaymentRow
	// 先更新時間：這筆如果一直失敗，也會排到後面，不會擋住其他筆。
	err := l.locked(ctx, brandID, id, func(tx pgx.Tx, row dbgen.GetLinePaymentRow) error {
		p = row
		return setStatus(ctx, tx, id, p.LinePayment.Status, nil)
	})
	if err != nil {
		return err
	}
	if p.LinePayment.Status == dbgen.LinePaymentStatusRefunding {
		return l.refund(ctx, brandID, id)
	}
	account, err := l.account(p)
	if err != nil {
		return err
	}
	state, err := l.gateway.Check(ctx, account, p.LinePayment.TransactionID)
	if err != nil {
		return err
	}
	if state != linepay.Authorized {
		return l.finish(ctx, brandID, id, state)
	}
	// 上次的扣款沒有送到。confirming 期間不能改訂單，所以金額仍然正確，可以再送一次。
	if err := l.gateway.Confirm(ctx, account, p.LinePayment.TransactionID, int(p.LinePayment.Total)); err != nil {
		return err
	}
	return l.finish(ctx, brandID, id, linepay.Completed)
}

// SettleLoop 定期執行 Settle，直到 ctx 取消。等待時間比 Confirm 的上限長，不會搶走還在進行的請求。
func (l *LinePay) SettleLoop(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		if err := l.Settle(ctx, time.Now().Add(-2*linepay.ConfirmTimeout)); err != nil && ctx.Err() == nil {
			l.logger.ErrorContext(ctx, "settle line payments failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// locked 先鎖門市再讀取付款：和點餐、結帳用同樣的順序，不會互相死鎖。完成後通知門市的畫面。
func (l *LinePay) locked(ctx context.Context, brandID, id uuid.UUID, fn func(tx pgx.Tx, p dbgen.GetLinePaymentRow) error) error {
	return database.InBrand(ctx, l.db, brandID, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		p, err := q.GetLinePayment(ctx, id)
		if err != nil {
			return fmt.Errorf("查詢付款失敗：%w", err)
		}
		if err := q.LockLocation(ctx, p.LinePayment.LocationID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		// 等鎖的時候狀態可能已經變了，要重新讀取。
		if p, err = q.GetLinePayment(ctx, id); err != nil {
			return fmt.Errorf("查詢付款失敗：%w", err)
		}
		if err := fn(tx, p); err != nil {
			return err
		}
		return live.Publish(ctx, q, p.LinePayment.LocationID)
	})
}

func (l *LinePay) account(p dbgen.GetLinePaymentRow) (linepay.Account, error) {
	secret, err := l.secrets.Open(p.ChannelSecret, p.LinePayment.LocationID[:])
	return linepay.Account{ChannelID: p.ChannelID, ChannelSecret: secret}, err
}

func subjectOf(p dbgen.GetLinePaymentRow) subject {
	return subject{visitID: p.LinePayment.VisitID, orderID: p.LinePayment.OrderID, takeoutID: p.LinePayment.TakeoutID}
}

func setStatus(ctx context.Context, tx pgx.Tx, id uuid.UUID, status dbgen.LinePaymentStatus, billID *uuid.UUID) error {
	err := dbgen.New(tx).SetLinePaymentStatus(ctx, dbgen.SetLinePaymentStatusParams{ID: id, Status: status, BillID: billID})
	if err != nil {
		return fmt.Errorf("更新付款狀態失敗：%w", err)
	}
	return nil
}

// payable 確認可以收 expectedTotal 這個金額。會鎖住門市，commit 之前金額不會變。
func payable(ctx context.Context, tx pgx.Tx, locationID uuid.UUID, s subject, expectedTotal int) (apigen.Charges, error) {
	if s.takeoutID != nil {
		return payableTakeout(ctx, tx, locationID, *s.takeoutID, expectedTotal)
	}
	c, state, err := lockCharge(ctx, tx, locationID, s, expectedTotal)
	if err == nil && state.Split && s.shareID == nil {
		return c, apierr.Conflict("bill_split", "the bill is split and must be paid share by share")
	}
	return c, err
}

// payableTakeout 確認還沒成立的線上外帶現在可以付款。
func payableTakeout(ctx context.Context, tx pgx.Tx, locationID, id uuid.UUID, expectedTotal int) (apigen.Charges, error) {
	if err := dbgen.New(tx).LockLocation(ctx, locationID); err != nil {
		return apigen.Charges{}, fmt.Errorf("鎖定門市失敗：%w", err)
	}
	total, err := takeout.Ready(ctx, tx, id, time.Now())
	if err != nil {
		return apigen.Charges{}, err
	}
	if total != expectedTotal {
		return apigen.Charges{}, apierr.Conflict("total_changed", "the total has changed")
	}
	return apigen.Charges{Subtotal: total, Total: total}, nil
}

// lockCharge 鎖住門市，算出應付金額，並確認還沒收過錢、金額和 expectedTotal 相同。
// 結帳其中一份時，s.shareID 是那一份，只確認它還沒付。
func lockCharge(ctx context.Context, tx pgx.Tx, locationID uuid.UUID, s subject, expectedTotal int) (c apigen.Charges, state order.PaymentState, err error) {
	q := dbgen.New(tx)
	// 點餐、取消品項、離席也都先鎖門市。
	if err := q.LockLocation(ctx, locationID); err != nil {
		return c, state, fmt.Errorf("鎖定門市失敗：%w", err)
	}
	c, err = charge(ctx, tx, locationID, s)
	if err != nil {
		return c, state, err
	}
	state, err = order.StateOf(ctx, q, s.visitID, s.orderID)
	if err != nil {
		return c, state, err
	}
	if s.shareID != nil {
		c, err = shareCharge(ctx, q, *s.visitID, *s.shareID, c)
	} else {
		err = state.RequireUnpaid()
	}
	switch {
	case err != nil:
		return c, state, err
	case c.Subtotal == 0:
		return c, state, errNothingToPay
	case c.Total != expectedTotal:
		// 按下結帳之前顧客又加點了，要先看到新的金額再付錢。
		return c, state, apierr.Conflict("total_changed", "the total has changed")
	}
	return c, state, nil
}

var errNothingToPay = apierr.Conflict("nothing_to_pay", "there is nothing to pay")

// ---- API ----

// PayVisitByLinePay 讓顧客在點餐頁付款。
func (h *Handler) PayVisitByLinePay(ctx context.Context, req apigen.PayVisitByLinePayRequestObject) (apigen.PayVisitByLinePayResponseObject, error) {
	enter := func(fn func(tx pgx.Tx, p payer) error) error {
		return access.InVisit(ctx, h.db, req.Body.Token, func(tx pgx.Tx, brandID uuid.UUID, v dbgen.GetVisitByTokenRow) error {
			return fn(tx, payer{
				brandID: brandID, locationID: v.LocationID, brandSlug: v.BrandSlug, brandName: v.BrandName,
				locationName: v.LocationName, subject: subject{visitID: &v.ID},
			})
		})
	}
	link, err := h.linePay.start(ctx, enter, req.Body.ExpectedTotal)
	if err != nil {
		return nil, err
	}
	return apigen.PayVisitByLinePay201JSONResponse{Url: link}, nil
}

// PayOrderByLinePay 產生外帶訂單的付款網址，由門市顯示成 QR code 給顧客掃描。
func (h *Handler) PayOrderByLinePay(ctx context.Context, req apigen.PayOrderByLinePayRequestObject) (apigen.PayOrderByLinePayResponseObject, error) {
	enter := func(fn func(tx pgx.Tx, p payer) error) error {
		return access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
			return fn(tx, payer{
				brandID: m.BrandID, locationID: l.ID, brandSlug: m.BrandSlug, brandName: m.BrandName,
				locationName: l.Name, cashier: &m.DisplayName, subject: subject{orderID: &req.Order},
			})
		})
	}
	link, err := h.linePay.start(ctx, enter, req.Body.ExpectedTotal)
	if err != nil {
		return nil, err
	}
	return apigen.PayOrderByLinePay201JSONResponse{Url: link}, nil
}

// PayOnlineTakeout 讓顧客付線上外帶。扣款成功後才成立訂單。
func (h *Handler) PayOnlineTakeout(ctx context.Context, req apigen.PayOnlineTakeoutRequestObject) (apigen.PayOnlineTakeoutResponseObject, error) {
	enter := func(fn func(tx pgx.Tx, p payer) error) error {
		return takeout.InTakeout(ctx, h.db, req.Body.Token, func(tx pgx.Tx, r dbgen.GetOnlineTakeoutByTokenRow) error {
			t := r.OnlineTakeout
			return fn(tx, payer{
				brandID: t.BrandID, locationID: t.LocationID, brandSlug: r.BrandSlug, brandName: r.BrandName,
				locationName: r.LocationName, subject: subject{takeoutID: &t.ID},
			})
		})
	}
	link, err := h.linePay.start(ctx, enter, req.Body.ExpectedTotal)
	if err != nil {
		return nil, err
	}
	return apigen.PayOnlineTakeout201JSONResponse{Url: link}, nil
}

// LookupPayment 讓顧客查看付款結果。
func (h *Handler) LookupPayment(ctx context.Context, req apigen.LookupPaymentRequestObject) (apigen.LookupPaymentResponseObject, error) {
	brandID, id, err := h.findPayment(ctx, req.Body.Token)
	if err != nil {
		return nil, err
	}
	p, err := h.guestPayment(ctx, brandID, id)
	return apigen.LookupPayment200JSONResponse(p), err
}

// ConfirmPayment 在顧客從 LINE Pay 回來之後扣款。
func (h *Handler) ConfirmPayment(ctx context.Context, req apigen.ConfirmPaymentRequestObject) (apigen.ConfirmPaymentResponseObject, error) {
	brandID, id, err := h.findPayment(ctx, req.Body.Token)
	if err != nil {
		return nil, err
	}
	if err := h.linePay.confirm(ctx, brandID, id); err != nil {
		return nil, err
	}
	p, err := h.guestPayment(ctx, brandID, id)
	return apigen.ConfirmPayment200JSONResponse(p), err
}

func (h *Handler) findPayment(ctx context.Context, raw string) (brandID, id uuid.UUID, err error) {
	missing := apierr.NotFound("payment not found")
	brandID, hash, err := token.Parse(raw)
	if err != nil {
		return brandID, id, missing
	}
	err = database.InBrand(ctx, h.db, brandID, func(tx pgx.Tx) (err error) {
		id, err = dbgen.New(tx).FindLinePayment(ctx, hash)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return brandID, id, missing
	}
	if err != nil {
		return brandID, id, fmt.Errorf("查詢付款失敗：%w", err)
	}
	return brandID, id, nil
}

func (h *Handler) guestPayment(ctx context.Context, brandID, id uuid.UUID) (apigen.GuestPayment, error) {
	var p dbgen.GetLinePaymentRow
	err := database.InBrand(ctx, h.db, brandID, func(tx pgx.Tx) (err error) {
		p, err = dbgen.New(tx).GetLinePayment(ctx, id)
		return err
	})
	if err != nil {
		return apigen.GuestPayment{}, fmt.Errorf("查詢付款失敗：%w", err)
	}
	return apigen.GuestPayment{
		BrandName: p.BrandName, LocationName: p.LocationName, Total: int(p.LinePayment.Total),
		Status: apigen.LinePaymentStatus(p.LinePayment.Status), Takeout: p.LinePayment.TakeoutID != nil,
	}, nil
}
