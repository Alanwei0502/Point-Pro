package bill

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/audit"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/order"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

var errDiscountNotFound = apierr.NotFound("discount not found")

// ListDiscounts 列出門市可以選用的折扣。
func (h *Handler) ListDiscounts(ctx context.Context, req apigen.ListDiscountsRequestObject) (apigen.ListDiscountsResponseObject, error) {
	res := apigen.ListDiscounts200JSONResponse{}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		rows, err := dbgen.New(tx).ListDiscounts(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢折扣失敗：%w", err)
		}
		for _, r := range rows {
			res = append(res, apigen.Discount{Id: r.ID, Name: r.Name, Percent: toInt(r.Percent), Amount: toInt(r.Amount)})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// CreateDiscount 新增折扣，之後店員結帳時可以選用。
func (h *Handler) CreateDiscount(ctx context.Context, req apigen.CreateDiscountRequestObject) (apigen.CreateDiscountResponseObject, error) {
	b := req.Body
	if (b.Percent == nil) == (b.Amount == nil) {
		return nil, apierr.Invalid("discount_kind", "fill in either percent or amount")
	}
	var id uuid.UUID
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) (err error) {
		id, err = dbgen.New(tx).CreateDiscount(ctx, dbgen.CreateDiscountParams{
			BrandID: m.BrandID, LocationID: l.ID, Name: b.Name, Percent: toInt32(b.Percent), Amount: toInt32(b.Amount),
		})
		if err != nil {
			return fmt.Errorf("新增折扣失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.DiscountAdded, audit.Detail{"location": l.Name, "name": b.Name})
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreateDiscount201JSONResponse{Id: id}, nil
}

// RemoveDiscount 刪除折扣。已經套用的客人存有自己的一份，不受影響。
func (h *Handler) RemoveDiscount(ctx context.Context, req apigen.RemoveDiscountRequestObject) (apigen.RemoveDiscountResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		name, err := dbgen.New(tx).RemoveDiscount(ctx, dbgen.RemoveDiscountParams{ID: req.Discount, LocationID: l.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errDiscountNotFound
		}
		if err != nil {
			return fmt.Errorf("刪除折扣失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.DiscountRemoved, audit.Detail{"location": l.Name, "name": name})
	})
	if err != nil {
		return nil, err
	}
	return apigen.RemoveDiscount204Response{}, nil
}

// SetVisitDiscount 替內用的客人套用或取消折扣。
func (h *Handler) SetVisitDiscount(ctx context.Context, req apigen.SetVisitDiscountRequestObject) (apigen.SetVisitDiscountResponseObject, error) {
	err := h.setDiscount(ctx, req.Brand, req.Location, req.Body.DiscountId, subject{visitID: &req.Visit, afterLeaving: true})
	if err != nil {
		return nil, err
	}
	return apigen.SetVisitDiscount204Response{}, nil
}

// SetOrderDiscount 替外帶訂單套用或取消折扣。
func (h *Handler) SetOrderDiscount(ctx context.Context, req apigen.SetOrderDiscountRequestObject) (apigen.SetOrderDiscountResponseObject, error) {
	err := h.setDiscount(ctx, req.Brand, req.Location, req.Body.DiscountId, subject{orderID: &req.Order})
	if err != nil {
		return nil, err
	}
	return apigen.SetOrderDiscount204Response{}, nil
}

// setDiscount 套用折扣，discountID 是 nil 就是取消。和結帳用同一個鎖，不會收錢的同時改金額。
func (h *Handler) setDiscount(ctx context.Context, brand, location string, discountID *uuid.UUID, s subject) error {
	return access.InLocation(ctx, h.db, brand, location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		before, err := charge(ctx, tx, l.ID, s) // 順便確認客人還在，或訂單存在
		if err != nil {
			return err
		}
		if err := order.PrepareChange(ctx, q, s.visitID, s.orderID); err != nil {
			return err
		}

		var d order.Discount
		if discountID != nil {
			row, err := q.GetDiscount(ctx, dbgen.GetDiscountParams{ID: *discountID, LocationID: l.ID})
			if errors.Is(err, pgx.ErrNoRows) {
				return errDiscountNotFound
			}
			if err != nil {
				return fmt.Errorf("查詢折扣失敗：%w", err)
			}
			d = order.Discount{Name: &row.Name, Percent: row.Percent, Amount: row.Amount}
		}
		if s.visitID != nil {
			err = q.SetVisitDiscount(ctx, dbgen.SetVisitDiscountParams{ID: *s.visitID, Name: d.Name, Percent: d.Percent, Amount: d.Amount})
		} else {
			err = q.SetOrderDiscount(ctx, dbgen.SetOrderDiscountParams{ID: *s.orderID, Name: d.Name, Percent: d.Percent, Amount: d.Amount})
		}
		if err != nil {
			return fmt.Errorf("套用折扣失敗：%w", err)
		}
		where, err := describe(ctx, tx, l.ID, s)
		if err != nil {
			return err
		}
		if err := live.Publish(ctx, q, l.ID); err != nil {
			return err
		}
		detail := audit.Detail{"location": l.Name, "subject": where}
		switch {
		case d.Name != nil:
			detail["name"] = *d.Name
			return audit.Record(ctx, tx, m, audit.DiscountApplied, detail)
		case before.Discount != nil:
			detail["name"] = before.Discount.Name
			return audit.Record(ctx, tx, m, audit.DiscountCancelled, detail)
		default: // 本來就沒有折扣
			return nil
		}
	})
}

// describe 是操作紀錄裡的對象：內用是桌號，外帶是訂單號碼。
func describe(ctx context.Context, tx pgx.Tx, locationID uuid.UUID, s subject) (string, error) {
	if s.orderID != nil {
		o, err := order.Takeout(ctx, tx, locationID, *s.orderID)
		return "#" + strconv.Itoa(o.Number), err
	}
	v, err := dbgen.New(tx).GetVisit(ctx, dbgen.GetVisitParams{ID: *s.visitID, LocationID: locationID})
	if err != nil {
		return "", fmt.Errorf("查詢來客失敗：%w", err)
	}
	return strings.Join(v.TableNames, "、"), nil
}

func toInt(v *int32) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

func toInt32(v *int) *int32 {
	if v == nil {
		return nil
	}
	n := int32(*v)
	return &n
}
