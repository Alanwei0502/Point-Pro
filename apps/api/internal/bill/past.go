package bill

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/order"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// Past 是斷網時在店裡收的現金，恢復後才補上來。VisitID 與 OrderID 剛好有一個。
type Past struct {
	ID               uuid.UUID
	VisitID, OrderID *uuid.UUID
	Total            int
	ServiceCharge    int
	Discount         *apigen.AppliedDiscount
	Cashier          string
	At               time.Time
}

// CollectPast 用收到的金額成立帳單，due 是系統算的應付金額，兩者不同時由呼叫的人標出來。
// 已經付過時不成立第二張帳單，paid 是 true：營業額不會算兩次，多收的錢由店長退還。
// 要先鎖住門市。LINE Pay 正在扣款時回傳錯誤，稍後再試。
func CollectPast(ctx context.Context, tx pgx.Tx, l dbgen.Location, p Past) (due int, paid bool, err error) {
	q, s := dbgen.New(tx), subject{visitID: p.VisitID, orderID: p.OrderID, received: true}
	c, err := charge(ctx, tx, l.ID, s)
	if err != nil {
		return 0, false, err
	}
	state, err := order.StateOf(ctx, q, p.VisitID, p.OrderID)
	switch {
	case err != nil:
		return 0, false, err
	case state.Cancelled:
		return 0, false, apierr.NotFound("the online takeout was cancelled")
	case state.Paid || state.PartlyPaid:
		return c.Total, true, nil
	case state.Split: // 拆好了還沒有人付，就遇到斷網而整桌一起付
		if err := order.RemoveShares(ctx, q, *p.VisitID); err != nil {
			return 0, false, err
		}
	}
	if _, err := createBill(ctx, q, dbgen.CreateBillParams{
		ID: &p.ID, BrandID: l.BrandID, LocationID: l.ID, VisitID: p.VisitID, OrderID: p.OrderID,
		Method: dbgen.PaymentMethodCash, Cashier: &p.Cashier, ReceivedAt: &p.At,
	}, apigen.Charges{Total: p.Total, ServiceCharge: p.ServiceCharge, Discount: p.Discount}); err != nil {
		return 0, false, err
	}
	return c.Total, false, live.Publish(ctx, q, l.ID)
}
