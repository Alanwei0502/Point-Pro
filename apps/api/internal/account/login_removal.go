package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

// Logins 是存放登入帳號的服務，正式環境是 Cognito。
type Logins interface {
	// Remove 刪除登入帳號，已經不存在也算成功。回傳 false 代表這個帳號要保留（平台管理者）。
	Remove(ctx context.Context, subject string) (bool, error)
}

// RemoveLogins 刪除離開所有品牌滿 7 天的人的登入帳號，回傳刪除了幾個。
// 誰要刪除由資料庫在移除成員時記下（見 migration 00044）。失敗的留到下一次再試，不影響其他人。
func RemoveLogins(ctx context.Context, db database.Beginner, logins Logins) (int, error) {
	// 先提交「開始刪除」再呼叫登入服務：提交之後這些人就不能加入品牌，也不會邊等網路邊鎖住資料。
	var subjects []string
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) (err error) {
		subjects, err = dbgen.New(tx).ClaimLoginRemovals(ctx)
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("取出要刪除的登入帳號失敗：%w", err)
	}

	removed := 0
	var failures []error
	for _, subject := range subjects {
		ok, err := logins.Remove(ctx, subject)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			return dbgen.New(tx).FinishLoginRemoval(ctx, dbgen.FinishLoginRemovalParams{CognitoSub: subject, Removed: ok})
		})
		if err != nil {
			failures = append(failures, fmt.Errorf("記錄登入帳號已刪除失敗：%w", err))
			continue
		}
		if ok {
			removed++
		}
	}
	return removed, errors.Join(failures...)
}

// RemoveLoginsDaily 啟動時執行一次，之後每 24 小時一次，直到 ctx 取消。做法和 reservation.AnonymizeDaily 相同。
func RemoveLoginsDaily(ctx context.Context, db database.Beginner, logins Logins, logger *slog.Logger) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		n, err := RemoveLogins(ctx, db, logins)
		if ctx.Err() != nil { // 正在關閉，不是真的失敗；下次啟動會再執行
			return
		}
		if err != nil {
			logger.ErrorContext(ctx, "remove logins failed", "error", err)
		}
		logger.InfoContext(ctx, "logins removed", "count", n)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
