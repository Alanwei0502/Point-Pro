package access

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

// InShop 讓沒有登入的顧客查看品牌的公開內容：由網址上的代稱找出品牌，再於該品牌的交易裡執行 fn。
// 品牌停用時顧客頁暫停，連讀取也不行。
// RLS 只保證不會看到別的品牌；fn 要自己確定回傳的內容都可以公開。
func InShop(ctx context.Context, db database.Beginner, brandSlug string, fn func(tx pgx.Tx, brand dbgen.PublicBrand) error) error {
	var brand dbgen.PublicBrand
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) (err error) {
		brand, err = dbgen.New(tx).FindPublicBrand(ctx, brandSlug)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return apierr.NotFound("brand not found")
	}
	if err != nil {
		return fmt.Errorf("查詢品牌失敗：%w", err)
	}
	if brand.Suspended {
		return database.ErrBrandSuspended
	}
	return database.InBrand(ctx, db, brand.ID, func(tx pgx.Tx) error { return fn(tx, brand) })
}

// ShopLocation 取得顧客網址上的門市。要在 InShop 裡使用。
func ShopLocation(ctx context.Context, tx pgx.Tx, slug string) (dbgen.Location, error) {
	location, err := dbgen.New(tx).GetLocationBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return dbgen.Location{}, apierr.NotFound("location not found")
	}
	if err != nil {
		return dbgen.Location{}, fmt.Errorf("查詢門市失敗：%w", err)
	}
	return location, nil
}
