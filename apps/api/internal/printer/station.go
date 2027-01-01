package printer

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/live"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
)

// Stations 是品牌的出餐區，先建立的在前面。
func Stations(ctx context.Context, q *dbgen.Queries) ([]apigen.Station, error) {
	rows, err := q.ListStations(ctx)
	if err != nil {
		return nil, fmt.Errorf("查詢出餐區失敗：%w", err)
	}
	stations := make([]apigen.Station, 0, len(rows))
	for _, r := range rows {
		stations = append(stations, apigen.Station{Id: r.ID, Name: r.Name})
	}
	return stations, nil
}

// GetKitchenPrinters 回傳每個出餐區的廚房單由哪一台印。
func (h *Handler) GetKitchenPrinters(ctx context.Context, req apigen.GetKitchenPrintersRequestObject) (apigen.GetKitchenPrintersResponseObject, error) {
	res := apigen.GetKitchenPrinters200JSONResponse{Printers: []apigen.StationPrinter{}}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) (err error) {
		q := dbgen.New(tx)
		if res.Stations, err = Stations(ctx, q); err != nil {
			return err
		}
		rows, err := q.ListStationPrinters(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢廚房單的設定失敗：%w", err)
		}
		for _, r := range rows {
			res.Printers = append(res.Printers, apigen.StationPrinter{StationId: r.StationID, PrinterId: r.PrinterID})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SetKitchenPrinters 整組取代廚房單的設定，沒有列出的出餐區不印。
func (h *Handler) SetKitchenPrinters(ctx context.Context, req apigen.SetKitchenPrintersRequestObject) (apigen.SetKitchenPrintersResponseObject, error) {
	invalid := apierr.Invalid("kitchen_printer_invalid", "a station or printer does not exist, or a station is listed twice")
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		// 同時儲存的排隊執行，後來的整組取代前面的。
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		printers, err := q.LockPrinters(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢出單機失敗：%w", err)
		}
		stations, err := Stations(ctx, q)
		if err != nil {
			return err
		}
		if err := q.ClearStationPrinters(ctx, l.ID); err != nil {
			return fmt.Errorf("清除廚房單的設定失敗：%w", err)
		}
		used := map[uuid.UUID]bool{}
		for _, p := range req.Body.Printers {
			var station uuid.UUID // 全部是 0 代表沒有分區的餐點
			if p.StationId != nil {
				station = *p.StationId
			}
			known := p.StationId == nil || slices.ContainsFunc(stations, func(s apigen.Station) bool { return s.Id == station })
			if !known || used[station] || !slices.ContainsFunc(printers, func(r dbgen.LockPrintersRow) bool { return r.ID == p.PrinterId }) {
				return invalid
			}
			used[station] = true
			if err := q.SetStationPrinter(ctx, dbgen.SetStationPrinterParams{
				BrandID: m.BrandID, LocationID: l.ID, StationID: p.StationId, PrinterID: p.PrinterId,
			}); err != nil {
				return fmt.Errorf("儲存廚房單的設定失敗：%w", err)
			}
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetKitchenPrinters204Response{}, nil
}
