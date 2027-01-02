package order

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
)

// PaymentState 是來客或外帶訂單收款到哪裡了。
type PaymentState struct {
	Paid, PartlyPaid bool
	Split            bool // 已經拆帳，還沒有全部付清
	Cancelled        bool // 線上外帶已經取消並退款
}

// StateOf 查詢收款的狀態。LINE Pay 正在扣款時還不知道答案，會回傳錯誤，請使用者稍後再試。
func StateOf(ctx context.Context, q *dbgen.Queries, visitID, orderID *uuid.UUID) (PaymentState, error) {
	s, err := q.GetPaymentState(ctx, dbgen.GetPaymentStateParams{VisitID: visitID, OrderID: orderID})
	if err != nil {
		return PaymentState{}, fmt.Errorf("查詢帳單失敗：%w", err)
	}
	if s.Confirming {
		return PaymentState{}, apierr.Conflict("payment_in_progress", "a LINE Pay payment is being confirmed")
	}
	split := s.OpenShares > 0
	return PaymentState{Paid: s.Charged && !split, PartlyPaid: s.Charged && split, Split: split, Cancelled: s.Cancelled}, nil
}

// RequireUnpaid 確認還沒收過錢。收錢之後金額就固定了，要改得先作廢帳單。
func (s PaymentState) RequireUnpaid() error {
	switch {
	case s.Cancelled:
		return apierr.Conflict("takeout_cancelled", "the online takeout was cancelled and refunded")
	case s.Paid:
		return apierr.Conflict("already_paid", "already paid")
	case s.PartlyPaid:
		return apierr.Conflict("partly_paid", "part of the bill has been paid")
	default:
		return nil
	}
}

// PrepareChange 在改變應付金額（點餐、取消品項、改折扣）之前呼叫。
// 還沒有人付款的拆帳會取消：那是用舊的金額拆的，要重新拆。
func PrepareChange(ctx context.Context, q *dbgen.Queries, visitID, orderID *uuid.UUID) error {
	s, err := StateOf(ctx, q, visitID, orderID)
	if err != nil {
		return err
	}
	if err := s.RequireUnpaid(); err != nil {
		return err
	}
	if !s.Split {
		return nil
	}
	return RemoveShares(ctx, q, *visitID)
}

// RemoveShares 取消目前的拆帳。要先確認沒有收過錢。
func RemoveShares(ctx context.Context, q *dbgen.Queries, visitID uuid.UUID) error {
	if err := q.RemoveBillShares(ctx, visitID); err != nil {
		return fmt.Errorf("取消拆帳失敗：%w", err)
	}
	return nil
}
