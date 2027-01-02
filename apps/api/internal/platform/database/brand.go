// Package database 提供各領域共用的資料庫存取方式。
package database

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// ErrBrandSuspended 代表品牌已被平台管理者停用，不能修改資料。
var ErrBrandSuspended = &apierr.Error{Status: http.StatusForbidden, Code: "brand_suspended", Message: "brand is suspended"}

// ErrBusy 代表等太久還拿不到鎖：同一家門市有別的操作卡住了，稍後重試就好。
var ErrBusy = &apierr.Error{Status: http.StatusServiceUnavailable, Code: "busy", Message: "another operation is in progress"}

// ErrLoginRemoved 代表這個人的登入帳號已經（或正在）刪除，只是 access token 還沒過期，不能再加入品牌。
var ErrLoginRemoved = apierr.Unauthorized("login has been removed")

// Beginner 是能開始交易的東西，實際上是 *pgxpool.Pool。
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// InBrand 開一個交易執行 fn，交易裡只看得到、也只改得到 brandID 這個品牌的資料（ADR-0008）。
// fn 回傳錯誤時整個交易會 rollback。
//
// 品牌停用時交易是唯讀的，寫入會回傳 ErrBrandSuspended。等鎖太久會回傳 ErrBusy。
//
// 所有業務資料表的讀寫都要經過這裡；直接用連線池查詢會因為沒有設定品牌而查不到任何資料。
func InBrand(ctx context.Context, db Beginner, brandID uuid.UUID, fn func(tx pgx.Tx) error) error {
	// 零值幾乎一定是呼叫端忘記帶品牌。直接報錯，比默默查不到資料容易發現。
	if brandID == uuid.Nil {
		return errors.New("沒有指定品牌")
	}

	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT enter_brand($1)", brandID); err != nil {
			return fmt.Errorf("設定目前的品牌失敗：%w", err)
		}
		return fn(tx)
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "25006": // read_only_sql_transaction
			return ErrBrandSuspended
		case "55P03": // lock_not_available
			return ErrBusy
		case "TK001": // 資料表 members 的 trigger keep_login
			return ErrLoginRemoved
		}
	}
	return err
}

func InBrandSnapshot(ctx context.Context, db Beginner, brandID uuid.UUID, fn func(tx pgx.Tx) error) error {
	if brandID == uuid.Nil {
		return errors.New("沒有指定品牌")
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY"); err != nil {
			return fmt.Errorf("固定讀取的時間點失敗：%w", err)
		}
		if _, err := tx.Exec(ctx, "SELECT enter_brand($1)", brandID); err != nil {
			return fmt.Errorf("設定目前的品牌失敗：%w", err)
		}
		return fn(tx)
	})
}

func InBrandEvenIfSuspended(ctx context.Context, db Beginner, brandID uuid.UUID, fn func(tx pgx.Tx) error) error {
	if brandID == uuid.Nil {
		return errors.New("沒有指定品牌")
	}
	return withSetting(ctx, db, "app.brand_id", brandID.String(), fn)
}

// AsUser 開一個交易執行 fn，交易裡可以用 my_memberships 查詢 sub 這個人屬於哪些品牌。
// 這時還沒有選定品牌，所以看不到任何業務資料。
func AsUser(ctx context.Context, db Beginner, sub string, fn func(tx pgx.Tx) error) error {
	if sub == "" {
		return errors.New("沒有指定登入的人")
	}
	return withSetting(ctx, db, "app.user_sub", sub, fn)
}

// AsPlatformAdmin 開一個交易執行 fn，交易裡可以用 platform_brands 查詢所有品牌，也可以停用品牌。
// 呼叫的人要先確認登入的人是平台管理者。
func AsPlatformAdmin(ctx context.Context, db Beginner, fn func(tx pgx.Tx) error) error {
	return withSetting(ctx, db, "app.platform_admin", "on", fn)
}

func withSetting(ctx context.Context, db Beginner, name, value string, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// 第三個參數 true 代表只在這個交易內有效，連線還給連線池後不會留給下一個請求。
		if _, err := tx.Exec(ctx, "SELECT set_config($1, $2, true)", name, value); err != nil {
			return fmt.Errorf("設定 %s 失敗：%w", name, err)
		}
		return fn(tx)
	})
}

// ViolatesUnique 回報 err 是否違反指定的唯一性限制，用來把「重複」轉成看得懂的錯誤。
// 先查詢再新增擋不住兩個人同時送出，所以一律由資料庫的限制判斷。
func ViolatesUnique(err error, constraint string) bool {
	return violates(err, "23505", constraint)
}

// ViolatesForeignKey 回報 err 是否違反指定的外鍵：參照的資料不存在，或還有別的資料參照它。
func ViolatesForeignKey(err error, constraint string) bool {
	return violates(err, "23503", constraint)
}

// ViolatesExclusion 回報 err 是否違反指定的排除限制，例如同一張桌子的時段重疊。
func ViolatesExclusion(err error, constraint string) bool {
	return violates(err, "23P01", constraint)
}

func violates(err error, code, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && pgErr.ConstraintName == constraint
}
