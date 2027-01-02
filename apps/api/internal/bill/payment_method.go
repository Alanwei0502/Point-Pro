package bill

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/audit"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// maxPaymentMethods 是一家門市最多幾個自訂的付款方式：結帳畫面要一眼看完，不能捲動。
const maxPaymentMethods = 10

// ListPaymentMethods 列出門市自訂的付款方式。
func (h *Handler) ListPaymentMethods(ctx context.Context, req apigen.ListPaymentMethodsRequestObject) (apigen.ListPaymentMethodsResponseObject, error) {
	res := apigen.ListPaymentMethods200JSONResponse{}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		rows, err := dbgen.New(tx).ListCustomPaymentMethods(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢付款方式失敗：%w", err)
		}
		for _, r := range rows {
			res = append(res, apigen.CustomPaymentMethod{Id: r.ID, Name: r.Name})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// CreatePaymentMethod 新增自訂的付款方式，之後店員結帳時可以選用。
func (h *Handler) CreatePaymentMethod(ctx context.Context, req apigen.CreatePaymentMethodRequestObject) (apigen.CreatePaymentMethodResponseObject, error) {
	name := req.Body.Name
	var id uuid.UUID
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		// 鎖住門市再檢查，同時新增時才不會重複或超過上限。
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		rows, err := q.ListCustomPaymentMethods(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢付款方式失敗：%w", err)
		}
		for _, r := range rows {
			if r.Name == name {
				return apierr.Conflict("payment_method_taken", "payment method already exists").About(name)
			}
		}
		if len(rows) >= maxPaymentMethods {
			return apierr.Conflict("too_many_payment_methods", "a location can have at most 10 custom payment methods")
		}
		id, err = q.CreateCustomPaymentMethod(ctx, dbgen.CreateCustomPaymentMethodParams{BrandID: m.BrandID, LocationID: l.ID, Name: name})
		if err != nil {
			return fmt.Errorf("新增付款方式失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.PaymentMethodAdded, audit.Detail{"location": l.Name, "name": name})
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreatePaymentMethod201JSONResponse{Id: id}, nil
}

// RemovePaymentMethod 刪除自訂的付款方式。帳單存有當時的名稱，不受影響。
func (h *Handler) RemovePaymentMethod(ctx context.Context, req apigen.RemovePaymentMethodRequestObject) (apigen.RemovePaymentMethodResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		name, err := dbgen.New(tx).RemoveCustomPaymentMethod(ctx, dbgen.RemoveCustomPaymentMethodParams{ID: req.Method, LocationID: l.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apierr.NotFound("payment method not found")
		}
		if err != nil {
			return fmt.Errorf("刪除付款方式失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.PaymentMethodRemoved, audit.Detail{"location": l.Name, "name": name})
	})
	if err != nil {
		return nil, err
	}
	return apigen.RemovePaymentMethod204Response{}, nil
}

// methodName 是結帳時選的自訂付款方式的名稱，其他付款方式沒有。
func methodName(ctx context.Context, q *dbgen.Queries, locationID uuid.UUID, in apigen.CheckoutInput) (*string, error) {
	if in.Method != apigen.CheckoutInputMethodOther {
		return nil, nil
	}
	notFound := apierr.Conflict("payment_method_not_found", "the payment method is not available")
	if in.CustomMethodId == nil {
		return nil, notFound
	}
	name, err := q.GetCustomPaymentMethod(ctx, dbgen.GetCustomPaymentMethodParams{ID: *in.CustomMethodId, LocationID: locationID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound
	}
	if err != nil {
		return nil, fmt.Errorf("查詢付款方式失敗：%w", err)
	}
	return &name, nil
}
