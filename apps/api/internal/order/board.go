package order

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/audit"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
)

// GetPickupBoardSetting 查看有沒有使用外帶叫號。
func (h *Handler) GetPickupBoardSetting(ctx context.Context, req apigen.GetPickupBoardSettingRequestObject) (apigen.GetPickupBoardSettingResponseObject, error) {
	var res apigen.GetPickupBoardSetting200JSONResponse
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(_ pgx.Tx, _ access.Member, l dbgen.Location) error {
		res.Enabled = l.PickupBoardEnabled
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SetPickupBoardSetting 設定要不要使用外帶叫號。只影響之後成立的訂單。
func (h *Handler) SetPickupBoardSetting(ctx context.Context, req apigen.SetPickupBoardSettingRequestObject) (apigen.SetPickupBoardSettingResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		if err := q.SetPickupBoard(ctx, dbgen.SetPickupBoardParams{ID: l.ID, Enabled: req.Body.Enabled}); err != nil {
			return fmt.Errorf("儲存外帶叫號的設定失敗：%w", err)
		}
		if err := live.Publish(ctx, q, l.ID); err != nil { // 門市裝置的選單要多出或拿掉看板
			return err
		}
		return audit.Record(ctx, tx, m, audit.PickupBoardSet, audit.Detail{"location": l.Name, "enabled": strconv.FormatBool(req.Body.Enabled)})
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetPickupBoardSetting204Response{}, nil
}
