package bill

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/audit"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
)

// GetServiceCharge 查看門市內用的服務費。
func (h *Handler) GetServiceCharge(ctx context.Context, req apigen.GetServiceChargeRequestObject) (apigen.GetServiceChargeResponseObject, error) {
	var res apigen.GetServiceCharge200JSONResponse
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(_ pgx.Tx, _ access.Member, l dbgen.Location) error {
		res.Percent = int(l.ServiceChargePercent)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SetServiceCharge 設定門市內用的服務費。已經入座的客人用入座時的費率，不受影響。
func (h *Handler) SetServiceCharge(ctx context.Context, req apigen.SetServiceChargeRequestObject) (apigen.SetServiceChargeResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		err := dbgen.New(tx).SetServiceCharge(ctx, dbgen.SetServiceChargeParams{ID: l.ID, Percent: int32(req.Body.Percent)})
		if err != nil {
			return fmt.Errorf("儲存服務費失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.ServiceChargeSet, audit.Detail{"location": l.Name, "percent": strconv.Itoa(req.Body.Percent)})
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetServiceCharge204Response{}, nil
}
