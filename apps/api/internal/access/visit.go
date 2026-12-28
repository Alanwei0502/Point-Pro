package access

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/token"
)

// InVisit 由點餐 QR code 的 token 找出來客，再於該品牌的交易裡執行 fn。
// 離席之後仍然找得到，由 fn 依 LeftAt 決定怎麼處理。
func InVisit(ctx context.Context, db database.Beginner, raw string, fn func(tx pgx.Tx, brandID uuid.UUID, v dbgen.GetVisitByTokenRow) error) error {
	brandID, hash, err := token.Parse(raw)
	if err != nil {
		return apierr.NotFound("visit not found")
	}
	return database.InBrand(ctx, db, brandID, func(tx pgx.Tx) error {
		v, err := dbgen.New(tx).GetVisitByToken(ctx, hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return apierr.NotFound("visit not found")
		}
		if err != nil {
			return fmt.Errorf("查詢來客失敗：%w", err)
		}
		if v.Suspended { // 顧客頁暫停，連查看也不行
			return database.ErrBrandSuspended
		}
		return fn(tx, brandID, v)
	})
}
