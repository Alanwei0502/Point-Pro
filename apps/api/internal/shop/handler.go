// Package shop 處理顧客看到的品牌首頁。
package shop

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

// Handler 處理 /shops。
type Handler struct {
	db database.Beginner
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner) *Handler { return &Handler{db: db} }

// GetShop 回傳品牌名稱與所有門市。
func (h *Handler) GetShop(ctx context.Context, req apigen.GetShopRequestObject) (apigen.GetShopResponseObject, error) {
	var res apigen.GetShop200JSONResponse
	err := access.InShop(ctx, h.db, req.Brand, func(tx pgx.Tx, brand dbgen.PublicBrand) error {
		locations, err := dbgen.New(tx).ListShopLocations(ctx)
		if err != nil {
			return fmt.Errorf("查詢門市失敗：%w", err)
		}
		res = apigen.GetShop200JSONResponse{Name: brand.Name, Locations: make([]apigen.ShopLocation, 0, len(locations))}
		for _, l := range locations {
			res.Locations = append(res.Locations, apigen.ShopLocation{Slug: l.Slug, Name: l.Name, Takeout: l.Takeout})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
