// Package bill 處理結帳與帳單。
package bill

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/audit"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/device"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/order"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/takeout"
)

// Handler 處理帳單的 API。
type Handler struct {
	db      database.Beginner
	linePay *LinePay
	now     func() time.Time
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner, linePay *LinePay) *Handler {
	return &Handler{db: db, linePay: linePay, now: time.Now}
}

// CheckoutVisit 是內用的結帳，由店員當面收現金或刷卡，涵蓋來客所有沒有取消的品項。
func (h *Handler) CheckoutVisit(ctx context.Context, req apigen.CheckoutVisitRequestObject) (apigen.CheckoutVisitResponseObject, error) {
	id, err := h.checkout(ctx, req.Brand, req.Location, *req.Body, subject{visitID: &req.Visit, afterLeaving: true})
	if err != nil {
		return nil, err
	}
	return apigen.CheckoutVisit201JSONResponse{Id: id}, nil
}

// CheckoutOrder 是外帶訂單的結帳，由店員當面收現金或刷卡。
func (h *Handler) CheckoutOrder(ctx context.Context, req apigen.CheckoutOrderRequestObject) (apigen.CheckoutOrderResponseObject, error) {
	id, err := h.checkout(ctx, req.Brand, req.Location, *req.Body, subject{orderID: &req.Order})
	if err != nil {
		return nil, err
	}
	return apigen.CheckoutOrder201JSONResponse{Id: id}, nil
}

// subject 是結帳的對象，visitID、orderID 與 takeoutID 剛好有一個。
type subject struct {
	visitID, orderID *uuid.UUID
	takeoutID        *uuid.UUID // 付清之後才會成立訂單的線上外帶
	shareID          *uuid.UUID // 拆帳時是哪一份，只有內用才有
	// afterLeaving 讓店員在作廢帳單之後，替已經離席的客人重新結帳，例如打烊對帳時才發現付款方式記錯。
	// 顧客自己付款時是 false：離席後 QR code 就失效了。
	afterLeaving bool
	// received 是錢已經收了，離席了也要入帳：離線收銀補傳用。
	received bool
}

func (h *Handler) checkout(ctx context.Context, brand, location string, in apigen.CheckoutInput, s subject) (id uuid.UUID, err error) {
	err = access.InLocation(ctx, h.db, brand, location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		received, err := h.receivedAt(in.ReceivedAt, l)
		if err != nil {
			return err
		}
		c, err := payable(ctx, tx, l.ID, s, in.ExpectedTotal)
		if err != nil {
			return err
		}
		name, err := methodName(ctx, q, l.ID, in)
		if err != nil {
			return err
		}
		id, err = createBill(ctx, q, dbgen.CreateBillParams{
			BrandID: m.BrandID, LocationID: l.ID, VisitID: s.visitID, OrderID: s.orderID, ShareID: s.shareID,
			Method: dbgen.PaymentMethod(in.Method), MethodName: name, Cashier: &m.DisplayName,
			ReceivedAt: received,
		}, c)
		if err != nil {
			return err
		}
		if err := atCounter(ctx, tx, l, counterWork{
			billID: id, receipt: in.PrintReceipt != nil && *in.PrintReceipt,
			// 補登的錢早就收進錢櫃了；折到 0 元的沒有收錢。
			drawer: in.Method == apigen.CheckoutInputMethodCash && received == nil && c.Total > 0,
		}); err != nil {
			return err
		}
		if received != nil {
			if err := audit.Record(ctx, tx, m, audit.BillBackdated, audit.Detail{
				"total": strconv.Itoa(c.Total), "receivedAt": received.Format("2006-01-02 15:04"), "location": l.Name,
			}); err != nil {
				return err
			}
		}
		return live.Publish(ctx, q, l.ID)
	})
	return id, err
}

// maxBackdate 是補登最多可以往前多久。夠用來補斷網時的帳，又不會改到早就對完的帳。
const maxBackdate = 7 * 24 * time.Hour

// receivedAt 解讀補登時填的實際收款時間，那是門市當地的時間。沒有填時回傳 nil。
func (h *Handler) receivedAt(in *string, l dbgen.Location) (*time.Time, error) {
	if in == nil {
		return nil, nil
	}
	zone, err := time.LoadLocation(l.Timezone)
	if err != nil {
		return nil, fmt.Errorf("門市 %s 的時區不正確：%w", l.ID, err)
	}
	at, err := time.ParseInLocation("2006-01-02T15:04", *in, zone)
	if now := h.now(); err != nil || at.After(now) || at.Before(now.Add(-maxBackdate)) {
		return nil, apierr.Invalid("received_at_invalid", "receivedAt must be within the last 7 days")
	}
	return &at, nil
}

// createBill 用算好的應付金額建立帳單。
func createBill(ctx context.Context, q *dbgen.Queries, p dbgen.CreateBillParams, c apigen.Charges) (uuid.UUID, error) {
	p.Total, p.ServiceCharge = int32(c.Total), int32(c.ServiceCharge)
	if c.Discount != nil {
		p.DiscountName, p.Discount = &c.Discount.Name, int32(c.Discount.Amount)
	}
	id, err := q.CreateBill(ctx, p)
	if err != nil {
		return id, fmt.Errorf("建立帳單失敗：%w", err)
	}
	if p.VisitID != nil {
		if err := q.AnswerAllCalls(ctx, *p.VisitID); err != nil {
			return id, fmt.Errorf("結束呼叫店員失敗：%w", err)
		}
	}
	return id, nil
}

// charge 算出結帳對象的應付金額，並鎖住來客。
func charge(ctx context.Context, tx pgx.Tx, locationID uuid.UUID, s subject) (apigen.Charges, error) {
	if s.orderID != nil {
		o, err := order.Takeout(ctx, tx, locationID, *s.orderID)
		if err != nil {
			return apigen.Charges{}, err
		}
		return *o.Charges, nil
	}
	v, err := dbgen.New(tx).LockVisit(ctx, dbgen.LockVisitParams{ID: *s.visitID, LocationID: locationID})
	if errors.Is(err, pgx.ErrNoRows) {
		return apigen.Charges{}, apierr.NotFound("visit not found")
	}
	if err != nil {
		return apigen.Charges{}, fmt.Errorf("鎖定來客失敗：%w", err)
	}
	if v.LeftAt != nil && !s.received && (!s.afterLeaving || !v.Voided) {
		return apigen.Charges{}, apierr.Conflict("visit_ended", "the visit has ended")
	}
	orders, err := order.OfVisit(ctx, tx, v.ID)
	return order.Charge(order.Subtotal(orders), order.Discount{Name: v.DiscountName, Percent: v.DiscountPercent, Amount: v.DiscountAmount}, int(v.ServiceChargePercent)), err
}

// ListBills 列出某一天的帳單與實收金額，用來對帳。
func (h *Handler) ListBills(ctx context.Context, req apigen.ListBillsRequestObject) (apigen.ListBillsResponseObject, error) {
	var res apigen.ListBills200JSONResponse
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		zone, err := time.LoadLocation(l.Timezone)
		if err != nil {
			return fmt.Errorf("門市 %s 的時區不正確：%w", l.ID, err)
		}
		y, m, d := h.now().In(zone).Date()
		if req.Params.Date != nil {
			y, m, d = req.Params.Date.Date()
		}
		start := time.Date(y, m, d, 0, 0, 0, 0, zone)
		rows, err := dbgen.New(tx).ListBills(ctx, dbgen.ListBillsParams{
			LocationID: l.ID, FromTime: start, UntilTime: time.Date(y, m, d+1, 0, 0, 0, 0, zone),
		})
		if err != nil {
			return fmt.Errorf("查詢帳單失敗：%w", err)
		}
		res = apigen.ListBills200JSONResponse{TimeZone: l.Timezone, Date: openapi_types.Date{Time: start}, Bills: []apigen.Bill{}}
		for _, r := range rows {
			b := apigen.Bill{
				Id: r.ID, VisitId: r.VisitID, Total: int(r.Total), ServiceCharge: int(r.ServiceCharge), Method: apigen.PaymentMethod(r.Method), MethodName: r.MethodName, Cashier: r.Cashier,
				PaidAt: r.PaidAt, ReceivedAt: r.ReceivedAt, Refunding: r.Refunding, VoidedAt: r.VoidedAt, Tables: r.TableNames, CustomerName: r.CustomerName, Offline: r.Offline,
			}
			if r.DiscountName != nil {
				b.Discount = &apigen.AppliedDiscount{Name: *r.DiscountName, Amount: int(r.Discount)}
			}
			if r.ShareNumber != nil {
				b.Share = &apigen.SharePosition{Number: int(*r.ShareNumber), Parts: int(*r.ShareParts)}
			}
			if r.OrderNumber != nil {
				n := int(*r.OrderNumber)
				b.OrderNumber = &n
			}
			if b.VoidedAt == nil {
				res.Total += b.Total
			}
			res.Bills = append(res.Bills, b)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// VoidBill 作廢帳單，之後可以修改訂單並重新結帳。需要主管授權。
// 用 LINE Pay 付的會自動退款；退款沒有成功時帳單仍然作廢，由 SettleLoop 繼續退。
func (h *Handler) VoidBill(ctx context.Context, req apigen.VoidBillRequestObject) (apigen.VoidBillResponseObject, error) {
	var denied error
	var brandID, refundID uuid.UUID
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		var approver string
		var err error
		approver, denied, err = device.Approve(ctx, tx, l.ID, *req.Body)
		if err != nil || denied != nil {
			return err
		}
		q := dbgen.New(tx)
		// 和清點現金用同一個鎖，退還的錢才分得出算在哪一次清點。
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		voided, err := q.VoidBill(ctx, dbgen.VoidBillParams{ID: req.Bill, LocationID: l.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apierr.NotFound("bill not found or already voided")
		}
		if err != nil {
			return fmt.Errorf("作廢帳單失敗：%w", err)
		}
		// 退還現金要開錢櫃。
		if err := atCounter(ctx, tx, l, counterWork{billID: req.Bill, drawer: voided.Method == dbgen.PaymentMethodCash && voided.Total > 0}); err != nil {
			return err
		}
		brandID = m.BrandID
		refundID, err = q.StartRefund(ctx, &req.Bill)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("開始退款失敗：%w", err)
		}
		// 線上外帶的錢會退給顧客，所以整張結束，不能再改收現金。
		if voided.OrderID != nil {
			if err := takeout.Close(ctx, tx, m.BrandID, l.ID, *voided.OrderID, ""); err != nil {
				return err
			}
		}
		if err := live.Publish(ctx, q, l.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, m, audit.BillVoided, audit.Detail{
			"total": strconv.Itoa(int(voided.Total)), "approver": approver, "location": l.Name,
		})
	})
	if err := errors.Join(err, denied); err != nil {
		return nil, err
	}
	h.refund(ctx, brandID, refundID)
	return apigen.VoidBill204Response{}, nil
}

// refund 立刻退款。沒有成功也不算失敗，SettleLoop 會繼續退。沒有要退的時候 id 是 uuid.Nil。
func (h *Handler) refund(ctx context.Context, brandID, id uuid.UUID) {
	if id == uuid.Nil {
		return
	}
	if err := h.linePay.refund(ctx, brandID, id); err != nil {
		h.linePay.logger.WarnContext(ctx, "line pay refund failed", "payment", id, "error", err)
	}
}

// CancelTakeout 取消還沒開始上的線上外帶並全額退款。錢只會退回原本付款的 LINE Pay，所以不用主管授權。
func (h *Handler) CancelTakeout(ctx context.Context, req apigen.CancelTakeoutRequestObject) (apigen.CancelTakeoutResponseObject, error) {
	var brandID, refundID uuid.UUID
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		t, err := q.FindOrderTakeout(ctx, dbgen.FindOrderTakeoutParams{OrderID: req.Order, LocationID: l.ID})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return apierr.NotFound("online takeout not found")
		case err != nil:
			return fmt.Errorf("查詢線上外帶失敗：%w", err)
		case t.Cancelled || t.BillID == nil: // 另一位店員剛剛取消了
			return nil
		}
		served, err := q.LockOrderItems(ctx, req.Order)
		if err != nil {
			return fmt.Errorf("鎖定訂單品項失敗：%w", err)
		}
		if slices.ContainsFunc(served, func(n int32) bool { return n > 0 }) {
			return apierr.Conflict("takeout_started", "some items have been served")
		}
		if err := takeout.Close(ctx, tx, m.BrandID, l.ID, req.Order, req.Body.Reason); err != nil {
			return err
		}
		voided, err := q.VoidBill(ctx, dbgen.VoidBillParams{ID: *t.BillID, LocationID: l.ID})
		if err != nil {
			return fmt.Errorf("作廢帳單失敗：%w", err)
		}
		brandID = m.BrandID
		if refundID, err = q.StartRefund(ctx, t.BillID); err != nil {
			return fmt.Errorf("開始退款失敗：%w", err)
		}
		if err := live.Publish(ctx, q, l.ID); err != nil {
			return err
		}
		// order_id：刪除顧客的個資時，靠它找到要清空哪幾筆的原因（erase_cancel_reasons）。
		return audit.Record(ctx, tx, m, audit.TakeoutCancelled, audit.Detail{
			"order_id": req.Order.String(), "order": strconv.Itoa(int(t.Number)), "total": strconv.Itoa(int(voided.Total)), "reason": req.Body.Reason, "location": l.Name,
		})
	})
	if err != nil {
		return nil, err
	}
	h.refund(ctx, brandID, refundID)
	return apigen.CancelTakeout204Response{}, nil
}
