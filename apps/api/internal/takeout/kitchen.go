package takeout

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/order"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

// printEvery 是多久檢查一次有沒有該印的廚房單。
const printEvery = 15 * time.Second

// PrintLoop 定期執行 PrintDue，直到 ctx 取消。
func PrintLoop(ctx context.Context, db database.Beginner, logger *slog.Logger) {
	ticker := time.NewTicker(printEvery)
	defer ticker.Stop()
	for {
		if err := PrintDue(ctx, db, logger, time.Now()); err != nil && ctx.Err() == nil {
			logger.ErrorContext(ctx, "print due takeouts failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// PrintDue 印出該開始做的線上外帶。程式停了一陣子，恢復之後也會補印。
func PrintDue(ctx context.Context, db database.Beginner, logger *slog.Logger, now time.Time) error {
	var due []dbgen.TakeoutsToPrintRow
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) (err error) {
		due, err = dbgen.New(tx).TakeoutsToPrint(ctx, now)
		return err
	})
	if err != nil {
		return fmt.Errorf("查詢該印的線上外帶失敗：%w", err)
	}
	for _, t := range due {
		err := database.InBrand(ctx, db, t.BrandID, func(tx pgx.Tx) error { return printTicket(ctx, tx, t.BrandID, t.ID) })
		if err != nil {
			// 一張失敗不影響其他張，下一輪會再試。
			logger.ErrorContext(ctx, "print takeout failed", "takeout", t.ID, "error", err)
		}
	}
	return nil
}

// printTicket 印一張線上外帶的廚房單。已經印過就不做任何事。
func printTicket(ctx context.Context, tx pgx.Tx, brandID, id uuid.UUID) error {
	t, err := dbgen.New(tx).ClaimTakeoutPrint(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("記錄廚房單已經印出失敗：%w", err)
	}
	return order.PrintNew(ctx, tx, brandID, t.LocationID, *t.OrderID)
}

// PickUpOrder 記錄顧客取走了外帶：線上外帶，以及使用外帶叫號時店員點的外帶。
func (h *Handler) PickUpOrder(ctx context.Context, req apigen.PickUpOrderRequestObject) (apigen.PickUpOrderResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		p, err := q.GetPickup(ctx, dbgen.GetPickupParams{ID: req.Order, LocationID: l.ID})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return apierr.NotFound("takeout not found")
		case err != nil:
			return fmt.Errorf("查詢外帶失敗：%w", err)
		case p.Cancelled:
			return apierr.Conflict("takeout_cancelled", "the online takeout was cancelled and refunded")
		case !p.AwaitingPickup: // 另一位店員剛剛按過了，或沒有取餐這一步
			return nil
		case !p.Cooked:
			return apierr.Conflict("order_not_ready", "some items are not served yet")
		}
		if err := q.SetPickedUp(ctx, req.Order); err != nil {
			return fmt.Errorf("記錄取餐失敗：%w", err)
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.PickUpOrder204Response{}, nil
}

// Close 結束一張已經成立的線上外帶，用在店員取消或店長作廢帳單：不再出現在廚房與待出餐，取餐時間空出來。
// 廚房已經拿到單子的，再印一張取消單。已經結束過就不做任何事。退款由呼叫的人處理。
func Close(ctx context.Context, tx pgx.Tx, brandID, locationID, orderID uuid.UUID, reason string) error {
	q := dbgen.New(tx)
	printedAt, err := q.CancelTakeout(ctx, dbgen.CancelTakeoutParams{OrderID: orderID, Reason: reason})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("取消線上外帶失敗：%w", err)
	}
	if printedAt == nil {
		return nil
	}
	return order.PrintCancelled(ctx, tx, brandID, locationID, orderID)
}
