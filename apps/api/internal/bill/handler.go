// Package bill 處理結帳與帳單。
package bill

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/audit"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/device"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/live"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/order"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
)

// Handler 處理帳單的 API。
type Handler struct {
	db  database.Beginner
	now func() time.Time
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner) *Handler { return &Handler{db: db, now: time.Now} }

// CheckoutVisit 是內用結帳，涵蓋來客所有沒有取消的品項。
func (h *Handler) CheckoutVisit(ctx context.Context, req apigen.CheckoutVisitRequestObject) (apigen.CheckoutVisitResponseObject, error) {
	id, err := h.checkout(ctx, req.Brand, req.Location, *req.Body, subject{visitID: &req.Visit})
	if err != nil {
		return nil, err
	}
	return apigen.CheckoutVisit201JSONResponse{Id: id}, nil
}

// CheckoutOrder 是外帶訂單結帳。
func (h *Handler) CheckoutOrder(ctx context.Context, req apigen.CheckoutOrderRequestObject) (apigen.CheckoutOrderResponseObject, error) {
	id, err := h.checkout(ctx, req.Brand, req.Location, *req.Body, subject{orderID: &req.Order})
	if err != nil {
		return nil, err
	}
	return apigen.CheckoutOrder201JSONResponse{Id: id}, nil
}

// subject 是結帳的對象，兩個欄位剛好有一個。
type subject struct{ visitID, orderID *uuid.UUID }

func (h *Handler) checkout(ctx context.Context, brand, location string, in apigen.CheckoutInput, s subject) (id uuid.UUID, err error) {
	err = h.inLocation(ctx, brand, location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		// 點餐、取消品項、離席也都先鎖門市，算出來的總額在 commit 之前不會變。
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		total, err := amount(ctx, tx, l.ID, s)
		if err != nil {
			return err
		}
		paid, err := q.HasLiveBill(ctx, dbgen.HasLiveBillParams{VisitID: s.visitID, OrderID: s.orderID})
		if err != nil {
			return fmt.Errorf("查詢帳單失敗：%w", err)
		}
		switch {
		case paid:
			return apierr.Conflict("already_paid", "already paid")
		case total == 0:
			return apierr.Conflict("nothing_to_pay", "there is nothing to pay")
		case total != in.ExpectedTotal:
			// 按下結帳之前顧客又加點了，要讓成員看到新的金額再收錢。
			return apierr.Conflict("total_changed", "the total has changed")
		}
		id, err = q.CreateBill(ctx, dbgen.CreateBillParams{
			BrandID: m.BrandID, LocationID: l.ID, VisitID: s.visitID, OrderID: s.orderID,
			Total: int32(total), Method: dbgen.PaymentMethod(in.Method), Cashier: m.DisplayName,
		})
		if err != nil {
			return fmt.Errorf("建立帳單失敗：%w", err)
		}
		return live.Publish(ctx, q, l.ID)
	})
	return id, err
}

func amount(ctx context.Context, tx pgx.Tx, locationID uuid.UUID, s subject) (int, error) {
	if s.orderID != nil {
		o, err := order.Takeout(ctx, tx, locationID, *s.orderID)
		return order.Total([]apigen.Order{o}), err
	}
	v, err := dbgen.New(tx).LockVisit(ctx, dbgen.LockVisitParams{ID: *s.visitID, LocationID: locationID})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, apierr.NotFound("visit not found")
	}
	if err != nil {
		return 0, fmt.Errorf("鎖定來客失敗：%w", err)
	}
	if v.LeftAt != nil {
		return 0, apierr.Conflict("visit_ended", "the visit has ended")
	}
	orders, err := order.OfVisit(ctx, tx, v.ID)
	return order.Total(orders), err
}

// ListBills 列出某一天的帳單與實收金額，用來對帳。
func (h *Handler) ListBills(ctx context.Context, req apigen.ListBillsRequestObject) (apigen.ListBillsResponseObject, error) {
	var res apigen.ListBills200JSONResponse
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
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
				Id: r.ID, Total: int(r.Total), Method: apigen.PaymentMethod(r.Method), Cashier: r.Cashier,
				PaidAt: r.PaidAt, VoidedAt: r.VoidedAt, Tables: r.TableNames, CustomerName: r.CustomerName,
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
func (h *Handler) VoidBill(ctx context.Context, req apigen.VoidBillRequestObject) (apigen.VoidBillResponseObject, error) {
	var denied error
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		var approver string
		var err error
		approver, denied, err = device.Approve(ctx, tx, l.ID, *req.Body)
		if err != nil || denied != nil {
			return err
		}
		q := dbgen.New(tx)
		total, err := q.VoidBill(ctx, dbgen.VoidBillParams{ID: req.Bill, LocationID: l.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apierr.NotFound("bill not found or already voided")
		}
		if err != nil {
			return fmt.Errorf("作廢帳單失敗：%w", err)
		}
		if err := live.Publish(ctx, q, l.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, m, audit.BillVoided, audit.Detail{
			"total": strconv.Itoa(int(total)), "approver": approver, "location": l.Name,
		})
	})
	if err := errors.Join(err, denied); err != nil {
		return nil, err
	}
	return apigen.VoidBill204Response{}, nil
}

func (h *Handler) inLocation(ctx context.Context, brand, location string, fn func(tx pgx.Tx, m access.Member, l dbgen.Location) error) error {
	return access.InBrand(ctx, h.db, brand, func(tx pgx.Tx, m access.Member) error {
		l, err := m.Location(ctx, tx, location)
		if err != nil {
			return err
		}
		return fn(tx, m, l)
	})
}
