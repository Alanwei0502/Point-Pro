package brand

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
)

// GetSetupChecklist 列出這家門市開始營業前還缺什麼。沒有自己的「已完成」記號，才不會和實際的設定不一致。
func (h *Handler) GetSetupChecklist(ctx context.Context, req apigen.GetSetupChecklistRequestObject) (apigen.GetSetupChecklistResponseObject, error) {
	res := apigen.GetSetupChecklist200JSONResponse{Missing: []apigen.SetupStep{}}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		has, err := dbgen.New(tx).GetSetup(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢門市的設定失敗：%w", err)
		}
		// 依建議的順序。還沒有餐點時只提醒去新增，不用再說沒有供應中的餐點。
		for _, step := range []struct {
			step    apigen.SetupStep
			missing bool
		}{
			{apigen.SetupStepMenu, !has.HasMenu},
			{apigen.SetupStepAvailableItem, has.HasMenu && !has.HasAvailableItem},
			{apigen.SetupStepTables, !has.HasTable},
			{apigen.SetupStepHours, !has.HasHours},
			{apigen.SetupStepPin, !has.HasPin},
			{apigen.SetupStepDevice, !has.HasDevice},
			{apigen.SetupStepCashFloat, l.CashFloat == 0},
		} {
			if step.missing {
				res.Missing = append(res.Missing, step.step)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
