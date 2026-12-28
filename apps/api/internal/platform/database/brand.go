// Package database 提供各領域共用的資料庫存取方式。
package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Beginner 是能開始交易的東西，實際上是 *pgxpool.Pool。
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// InBrand 開一個交易執行 fn，交易裡只看得到、也只改得到 brandID 這個品牌的資料（ADR-0008）。
// fn 回傳錯誤時整個交易會 rollback。
//
// 所有業務資料表的讀寫都要經過這裡；直接用連線池查詢會因為沒有設定品牌而查不到任何資料。
func InBrand(ctx context.Context, db Beginner, brandID uuid.UUID, fn func(tx pgx.Tx) error) error {
	// 零值幾乎一定是呼叫端忘記帶品牌。直接報錯，比默默查不到資料容易發現。
	if brandID == uuid.Nil {
		return errors.New("沒有指定品牌")
	}

	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// 第三個參數 true 代表只在這個交易內有效，連線還給連線池後不會留給下一個請求。
		if _, err := tx.Exec(ctx, "SELECT set_config('app.brand_id', $1, true)", brandID.String()); err != nil {
			return fmt.Errorf("設定目前的品牌失敗：%w", err)
		}
		return fn(tx)
	})
}
