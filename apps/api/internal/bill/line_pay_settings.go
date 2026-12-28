package bill

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/audit"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
)

// GetLinePay 查看門市有沒有設定 LINE Pay。channel secret 不會回傳。
func (h *Handler) GetLinePay(ctx context.Context, req apigen.GetLinePayRequestObject) (apigen.GetLinePayResponseObject, error) {
	var res apigen.GetLinePay200JSONResponse
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		a, err := dbgen.New(tx).GetLinePayAccount(ctx, l.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("查詢 LINE Pay 設定失敗：%w", err)
		}
		res = apigen.GetLinePay200JSONResponse{Enabled: true, ChannelId: &a.ChannelID}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SetLinePay 設定門市的商家帳戶。同一個帳戶只更新密鑰，換帳戶時保留舊的，之前的付款才退得了款。
func (h *Handler) SetLinePay(ctx context.Context, req apigen.SetLinePayRequestObject) (apigen.SetLinePayResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		sealed := h.linePay.secrets.Seal(req.Body.ChannelSecret, l.ID[:])
		current, err := q.GetLinePayAccount(ctx, l.ID)
		switch {
		case err != nil && !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("查詢 LINE Pay 設定失敗：%w", err)
		case err == nil && current.ChannelID == req.Body.ChannelId:
			err = q.UpdateLinePaySecret(ctx, dbgen.UpdateLinePaySecretParams{ID: current.ID, ChannelSecret: sealed})
		default:
			if _, err := q.RemoveLinePayAccount(ctx, l.ID); err != nil {
				return fmt.Errorf("停用原本的 LINE Pay 帳戶失敗：%w", err)
			}
			err = q.CreateLinePayAccount(ctx, dbgen.CreateLinePayAccountParams{
				BrandID: m.BrandID, LocationID: l.ID, ChannelID: req.Body.ChannelId, ChannelSecret: sealed,
			})
		}
		if err != nil {
			return fmt.Errorf("儲存 LINE Pay 設定失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.LinePaySet, audit.Detail{"location": l.Name, "channel": req.Body.ChannelId})
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetLinePay204Response{}, nil
}

// RemoveLinePay 停止使用 LINE Pay。
func (h *Handler) RemoveLinePay(ctx context.Context, req apigen.RemoveLinePayRequestObject) (apigen.RemoveLinePayResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		n, err := dbgen.New(tx).RemoveLinePayAccount(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("停用 LINE Pay 失敗：%w", err)
		}
		if n == 0 {
			return apierr.NotFound("LINE Pay is not set up")
		}
		return audit.Record(ctx, tx, m, audit.LinePayRemoved, audit.Detail{"location": l.Name})
	})
	if err != nil {
		return nil, err
	}
	return apigen.RemoveLinePay204Response{}, nil
}
