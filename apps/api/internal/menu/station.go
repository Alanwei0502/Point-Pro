package menu

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/printer"
)

// ListStations 列出品牌的出餐區。
func (h *Handler) ListStations(ctx context.Context, req apigen.ListStationsRequestObject) (apigen.ListStationsResponseObject, error) {
	var res apigen.ListStations200JSONResponse
	err := access.InBrand(ctx, h.db, req.Brand, func(tx pgx.Tx, _ access.Member) (err error) {
		res, err = printer.Stations(ctx, dbgen.New(tx))
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// CreateStation 新增出餐區。
func (h *Handler) CreateStation(ctx context.Context, req apigen.CreateStationRequestObject) (apigen.CreateStationResponseObject, error) {
	var id uuid.UUID
	err := h.changeMenu(ctx, req.Brand, func(_ pgx.Tx, q *dbgen.Queries, m access.Member) (err error) {
		id, err = q.CreateStation(ctx, dbgen.CreateStationParams{BrandID: m.BrandID, Name: req.Body.Name})
		return err
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreateStation201JSONResponse{Id: id}, nil
}

// RenameStation 修改出餐區的名稱。
func (h *Handler) RenameStation(ctx context.Context, req apigen.RenameStationRequestObject) (apigen.RenameStationResponseObject, error) {
	err := h.changeMenu(ctx, req.Brand, func(_ pgx.Tx, q *dbgen.Queries, _ access.Member) error {
		n, err := q.RenameStation(ctx, dbgen.RenameStationParams{ID: req.Station, Name: req.Body.Name})
		return mustAffect(n, err, "station not found")
	})
	if err != nil {
		return nil, err
	}
	return apigen.RenameStation204Response{}, nil
}

// DeleteStation 刪除出餐區，它的分類改成不分區，門市的出單機設定也一起移除。
func (h *Handler) DeleteStation(ctx context.Context, req apigen.DeleteStationRequestObject) (apigen.DeleteStationResponseObject, error) {
	err := h.changeMenu(ctx, req.Brand, func(_ pgx.Tx, q *dbgen.Queries, _ access.Member) error {
		n, err := q.DeleteStation(ctx, req.Station)
		return mustAffect(n, err, "station not found")
	})
	if err != nil {
		return nil, err
	}
	return apigen.DeleteStation204Response{}, nil
}

// stationError 把不存在的出餐區轉成使用者看得懂的錯誤。
func stationError(err error) error {
	if database.ViolatesForeignKey(err, "menu_categories_brand_id_station_id_fkey") {
		return apierr.Invalid("station_not_found", "station not found")
	}
	return err
}
