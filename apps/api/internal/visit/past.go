package visit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

// Past 是斷網時在店裡入座的客人，恢復後才補上來。
type Past struct {
	ID                   uuid.UUID
	TableIDs             []uuid.UUID
	PartySize            int
	ServiceChargePercent int
	At                   time.Time
}

// SeatPast 補上來客。桌子已經有別人、被訂走或移除時，來客仍然成立但沒有桌子，seated 是 false。
// 要先鎖住門市。
func SeatPast(ctx context.Context, tx pgx.Tx, l dbgen.Location, p Past) (seated bool, err error) {
	q := dbgen.New(tx)
	if _, err := q.CreateVisit(ctx, dbgen.CreateVisitParams{
		ID: &p.ID, BrandID: l.BrandID, LocationID: l.ID, PartySize: int32(p.PartySize), SeatedAt: p.At,
		ServiceChargePercent: int32(p.ServiceChargePercent),
	}); err != nil {
		return false, fmt.Errorf("建立來客失敗：%w", err)
	}
	// 佔用桌子失敗時只復原這一段。
	err = pgx.BeginFunc(ctx, tx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		until, err := freeUntil(ctx, q, l.ID, p.TableIDs, p.At, expectedEnd(l, p.At))
		if err != nil {
			return err
		}
		return hold(ctx, q, l, p.ID, p.At, until)
	})
	var refused *apierr.Error
	// 那段時間桌子上有過別組客人，就算已經離開也不能重疊。
	if errors.As(err, &refused) || database.ViolatesExclusion(err, "table_holds_no_overlap") {
		return false, live.Publish(ctx, q, l.ID)
	}
	if err != nil {
		return false, err
	}
	return true, live.Publish(ctx, q, l.ID)
}

// LeavePast 補上離席。已經離席時什麼都不做；還有錢沒付時不離席，回傳還差多少，交給店員處理。
// 要先鎖住門市。
func LeavePast(ctx context.Context, tx pgx.Tx, locationID, id uuid.UUID, at time.Time) (due *int, err error) {
	q := dbgen.New(tx)
	v, err := lockSeated(ctx, q, locationID, id)
	if errors.Is(err, errEnded) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	unpaid, err := balanceOf(ctx, tx, v)
	if err != nil {
		return nil, err
	}
	if unpaid.due {
		return &unpaid.total, nil
	}
	if at.Before(v.SeatedAt) {
		at = v.SeatedAt
	}
	return nil, leave(ctx, q, locationID, id, at)
}
