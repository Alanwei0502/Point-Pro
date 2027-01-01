package bill

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/live"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/order"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
)

// SplitBill 拆帳，取代先前還沒有人付款的拆法。
func (h *Handler) SplitBill(ctx context.Context, req apigen.SplitBillRequestObject) (apigen.SplitBillResponseObject, error) {
	in := req.Body
	if (in.Parts == nil) == (in.Shares == nil) {
		return nil, apierr.Invalid("split_kind", "exactly one of parts and shares is required")
	}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		c, s, err := lockCharge(ctx, tx, l.ID, subject{visitID: &req.Visit, afterLeaving: true}, in.ExpectedTotal)
		if err != nil {
			return err
		}
		if s.Split {
			if err := order.RemoveShares(ctx, q, req.Visit); err != nil {
				return err
			}
		}
		var shares []order.Share
		if in.Parts != nil {
			shares, err = order.SplitEvenly(c, *in.Parts)
		} else {
			var orders []apigen.Order
			if orders, err = order.OfVisit(ctx, tx, req.Visit); err != nil {
				return err
			}
			shares, err = order.SplitByItems(c, orders, *in.Shares)
		}
		if err != nil {
			return err
		}
		if err := saveShares(ctx, q, m.BrandID, req.Visit, shares); err != nil {
			return err
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.SplitBill204Response{}, nil
}

func saveShares(ctx context.Context, q *dbgen.Queries, brandID, visitID uuid.UUID, shares []order.Share) error {
	for i, s := range shares {
		id, err := q.CreateBillShare(ctx, dbgen.CreateBillShareParams{
			BrandID: brandID, VisitID: visitID, Number: int32(i + 1), Parts: int32(len(shares)),
			Discount: int32(s.Discount), ServiceCharge: int32(s.ServiceCharge), Total: int32(s.Total),
		})
		if err != nil {
			return fmt.Errorf("儲存拆帳失敗：%w", err)
		}
		for item, quantity := range s.Items {
			if err := q.AddBillShareItem(ctx, dbgen.AddBillShareItemParams{BrandID: brandID, ShareID: id, OrderItemID: item, Quantity: int32(quantity)}); err != nil {
				return fmt.Errorf("儲存拆帳的品項失敗：%w", err)
			}
		}
	}
	return nil
}

// CancelSplit 取消拆帳，回到整桌一起結帳。已經有人付款時要先作廢那一份。
func (h *Handler) CancelSplit(ctx context.Context, req apigen.CancelSplitRequestObject) (apigen.CancelSplitResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		if _, err := charge(ctx, tx, l.ID, subject{visitID: &req.Visit, afterLeaving: true}); err != nil { // 確認來客還在
			return err
		}
		if err := order.PrepareChange(ctx, q, &req.Visit, nil); err != nil {
			return err
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.CancelSplit204Response{}, nil
}

// CheckoutShare 收其中一份的錢。全部付清之後，來客才算已結帳。
func (h *Handler) CheckoutShare(ctx context.Context, req apigen.CheckoutShareRequestObject) (apigen.CheckoutShareResponseObject, error) {
	id, err := h.checkout(ctx, req.Brand, req.Location, *req.Body, subject{visitID: &req.Visit, shareID: &req.Share, afterLeaving: true})
	if err != nil {
		return nil, err
	}
	return apigen.CheckoutShare201JSONResponse{Id: id}, nil
}

// shareCharge 是其中一份的應付金額。c 是整桌的。
func shareCharge(ctx context.Context, q *dbgen.Queries, visitID, shareID uuid.UUID, c apigen.Charges) (apigen.Charges, error) {
	shares, err := q.ListBillShares(ctx, visitID)
	if err != nil {
		return c, fmt.Errorf("查詢拆帳失敗：%w", err)
	}
	for _, s := range shares {
		if s.ID != shareID {
			continue
		}
		if s.Paid {
			return c, apierr.Conflict("already_paid", "already paid")
		}
		if c.Discount != nil {
			c.Discount = &apigen.AppliedDiscount{Name: c.Discount.Name, Amount: int(s.Discount)}
		}
		c.ServiceCharge, c.Total = int(s.ServiceCharge), int(s.Total)
		return c, nil
	}
	// 拆完之後又點餐、改折扣或重新拆過。
	return c, apierr.Conflict("split_changed", "the bill is no longer split this way")
}
