package order

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// PauseOrdering 暫停顧客自己送單，時間到自動恢復。已經暫停時從現在重新計算。
func (h *Handler) PauseOrdering(ctx context.Context, req apigen.PauseOrderingRequestObject) (apigen.PauseOrderingResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		if err := q.PauseOrdering(ctx, dbgen.PauseOrderingParams{ID: l.ID, Minutes: int32(req.Body.Minutes)}); err != nil {
			return fmt.Errorf("暫停點餐失敗：%w", err)
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.PauseOrdering204Response{}, nil
}

// ResumeOrdering 提早恢復顧客送單。
func (h *Handler) ResumeOrdering(ctx context.Context, req apigen.ResumeOrderingRequestObject) (apigen.ResumeOrderingResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		if err := q.ResumeOrdering(ctx, l.ID); err != nil {
			return fmt.Errorf("恢復點餐失敗：%w", err)
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.ResumeOrdering204Response{}, nil
}

// PauseOf 是門市目前的暫停，沒有暫停時是 nil。
func PauseOf(ctx context.Context, q *dbgen.Queries, locationID uuid.UUID) (*apigen.OrderingPause, error) {
	p, err := q.GetOrderingPause(ctx, locationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查詢暫停點餐失敗：%w", err)
	}
	return &apigen.OrderingPause{Until: p.Until, LocalTime: p.LocalTime}, nil
}

// RequireAccepting 確認門市沒有暫停顧客送單。
func RequireAccepting(ctx context.Context, q *dbgen.Queries, locationID uuid.UUID) error {
	p, err := PauseOf(ctx, q, locationID)
	if err != nil || p == nil {
		return err
	}
	return apierr.Conflict("ordering_paused", "the location has paused guest orders").About(p.LocalTime)
}
