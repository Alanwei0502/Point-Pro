package reservation

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/waitlist"
)

// Anonymized 是這次清除了幾筆。
type Anonymized struct{ Reservations, Orders, OrderNotes, OnlineTakeouts, Waitlist int64 }

// Anonymize 清除滿 12 個月的顧客個資：訂位的姓名與聯絡方式，外帶訂單的取餐稱呼，
// 線上外帶的稱呼與電話，以及可能寫到顧客的餐點備註與取消原因。
// 候位結束時就已經清除，這裡只處理打烊時忘記移除的。重複執行沒有影響。
func Anonymize(ctx context.Context, db database.Beginner, now time.Time) (Anonymized, error) {
	var n Anonymized
	before := now.AddDate(-1, 0, 0)
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) (err error) {
		q := dbgen.New(tx)
		if n.Reservations, err = q.AnonymizeReservations(ctx, before); err != nil {
			return fmt.Errorf("清除訂位個資失敗：%w", err)
		}
		if n.Orders, err = q.AnonymizeOrders(ctx, before); err != nil {
			return fmt.Errorf("清除外帶訂單個資失敗：%w", err)
		}
		if n.OrderNotes, err = q.AnonymizeOrderNotes(ctx, before); err != nil {
			return fmt.Errorf("清除餐點備註失敗：%w", err)
		}
		if n.OnlineTakeouts, err = q.AnonymizeOnlineTakeouts(ctx, before); err != nil {
			return fmt.Errorf("清除線上外帶個資失敗：%w", err)
		}
		if n.Waitlist, err = q.CloseStaleWaitlist(ctx, now.Add(-waitlist.Expiry)); err != nil {
			return fmt.Errorf("結束忘記處理的候位失敗：%w", err)
		}
		return nil
	})
	if err != nil {
		return Anonymized{}, err
	}
	return n, nil
}

// AnonymizeDaily 啟動時執行一次，之後每 24 小時一次，直到 ctx 取消。
// 直接放在 API 程序裡，不用另外維護排程服務；同時有兩份在跑也沒關係。
func AnonymizeDaily(ctx context.Context, db database.Beginner, logger *slog.Logger) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		n, err := Anonymize(ctx, db, time.Now())
		switch {
		case ctx.Err() != nil: // 正在關閉，不是真的失敗；下次啟動會再執行
			return
		case err != nil:
			logger.ErrorContext(ctx, "anonymize failed", "error", err)
		default:
			logger.InfoContext(ctx, "anonymized", "reservations", n.Reservations, "orders", n.Orders, "order_notes", n.OrderNotes, "online_takeouts", n.OnlineTakeouts, "waitlist", n.Waitlist)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
