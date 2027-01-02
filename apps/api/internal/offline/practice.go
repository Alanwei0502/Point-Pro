package offline

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/device"
)

// RecordOfflinePractice 記下這一台剛剛練習過。
func (h *Handler) RecordOfflinePractice(ctx context.Context, _ apigen.RecordOfflinePracticeRequestObject) (apigen.RecordOfflinePracticeResponseObject, error) {
	err := device.InDevice(ctx, h.db, func(tx pgx.Tx, d dbgen.GetDeviceRow) error {
		if err := dbgen.New(tx).RecordPractice(ctx, d.ID); err != nil {
			return fmt.Errorf("記錄練習的時間失敗：%w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.RecordOfflinePractice204Response{}, nil
}
