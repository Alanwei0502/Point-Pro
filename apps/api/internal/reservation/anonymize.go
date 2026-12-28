package reservation

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
)

// Anonymize 清除結束滿 12 個月的訂位的個資，回傳處理的筆數。重複執行沒有影響。
func Anonymize(ctx context.Context, db database.Beginner, now time.Time) (int64, error) {
	var affected int64
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) (err error) {
		affected, err = dbgen.New(tx).AnonymizeReservations(ctx, now.AddDate(-1, 0, 0))
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("清除訂位個資失敗：%w", err)
	}
	return affected, nil
}

// AnonymizeDaily 啟動時執行一次，之後每 24 小時一次，直到 ctx 取消。
// 直接放在 API 程序裡，不用另外維護排程服務；同時有兩份在跑也沒關係。
func AnonymizeDaily(ctx context.Context, db database.Beginner, logger *slog.Logger) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		if n, err := Anonymize(ctx, db, time.Now()); err != nil {
			logger.ErrorContext(ctx, "anonymize reservations failed", "error", err)
		} else {
			logger.InfoContext(ctx, "anonymized reservations", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
