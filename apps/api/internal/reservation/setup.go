package reservation

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
)

// GetBookingRules 回傳門市的營業規則。
func (h *Handler) GetBookingRules(ctx context.Context, req apigen.GetBookingRulesRequestObject) (apigen.GetBookingRulesResponseObject, error) {
	var res apigen.GetBookingRules200JSONResponse
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		rows, err := dbgen.New(tx).ListOpeningHours(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢營業時間失敗：%w", err)
		}
		res = apigen.GetBookingRules200JSONResponse{
			TimeZone: l.Timezone, SlotMinutes: apigen.SlotMinutes(l.SlotMinutes), DiningMinutes: int(l.DiningMinutes),
			BookingDays: int(l.BookingDays), Hours: make([]apigen.OpeningHours, 0, len(rows)),
		}
		for _, r := range rows {
			res.Hours = append(res.Hours, apigen.OpeningHours{Weekday: int(r.Weekday), OpensAt: r.OpensAt, ClosesAt: r.ClosesAt})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// UpdateBookingRules 儲存營業規則。只影響之後的訂位，已經成立的訂位不會改變。
func (h *Handler) UpdateBookingRules(ctx context.Context, req apigen.UpdateBookingRulesRequestObject) (apigen.UpdateBookingRulesResponseObject, error) {
	if err := checkHours(req.Body.Hours); err != nil {
		return nil, err
	}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		if err := q.UpdateBookingRules(ctx, dbgen.UpdateBookingRulesParams{
			ID: l.ID, SlotMinutes: int32(req.Body.SlotMinutes), DiningMinutes: int32(req.Body.DiningMinutes), BookingDays: int32(req.Body.BookingDays),
		}); err != nil {
			return fmt.Errorf("儲存營業規則失敗：%w", err)
		}
		if err := q.ClearOpeningHours(ctx, l.ID); err != nil {
			return fmt.Errorf("清除營業時間失敗：%w", err)
		}
		for _, x := range req.Body.Hours {
			if err := q.CreateOpeningHours(ctx, dbgen.CreateOpeningHoursParams{
				BrandID: m.BrandID, LocationID: l.ID, Weekday: int16(x.Weekday), OpensAt: x.OpensAt, ClosesAt: x.ClosesAt,
			}); err != nil {
				return fmt.Errorf("儲存營業時間失敗：%w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.UpdateBookingRules204Response{}, nil
}

// checkHours 檢查每段營業時間的先後，以及同一天的各段沒有重疊。時間都是 HH:MM，可以直接比較字串。
func checkHours(hours []apigen.OpeningHours) error {
	sorted := slices.Clone(hours)
	slices.SortFunc(sorted, func(a, b apigen.OpeningHours) int {
		if a.Weekday != b.Weekday {
			return a.Weekday - b.Weekday
		}
		if a.OpensAt < b.OpensAt {
			return -1
		}
		return 1
	})
	for i, h := range sorted {
		overlaps := i > 0 && sorted[i-1].Weekday == h.Weekday && sorted[i-1].ClosesAt > h.OpensAt
		if h.OpensAt >= h.ClosesAt || overlaps {
			return apierr.Invalid("opening_hours_invalid", "opening hours are reversed or overlap")
		}
	}
	return nil
}

// ListTables 列出門市的桌位。
func (h *Handler) ListTables(ctx context.Context, req apigen.ListTablesRequestObject) (apigen.ListTablesResponseObject, error) {
	res := apigen.ListTables200JSONResponse{}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		rows, err := dbgen.New(tx).ListTables(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢桌位失敗：%w", err)
		}
		for _, r := range rows {
			res = append(res, apigen.Table{Id: r.ID, Name: r.Name, Capacity: int(r.Capacity), Placement: Placement(r)})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// CreateTable 新增桌位。
func (h *Handler) CreateTable(ctx context.Context, req apigen.CreateTableRequestObject) (apigen.CreateTableResponseObject, error) {
	var id uuid.UUID
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) (err error) {
		id, err = dbgen.New(tx).CreateTable(ctx, dbgen.CreateTableParams{
			BrandID: m.BrandID, LocationID: l.ID, Name: req.Body.Name, Capacity: int32(req.Body.Capacity),
		})
		return tableNameError(err)
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreateTable201JSONResponse{Id: id}, nil
}

// UpdateTable 修改桌位。
func (h *Handler) UpdateTable(ctx context.Context, req apigen.UpdateTableRequestObject) (apigen.UpdateTableResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		n, err := dbgen.New(tx).UpdateTable(ctx, dbgen.UpdateTableParams{
			ID: req.Table, LocationID: l.ID, Name: req.Body.Name, Capacity: int32(req.Body.Capacity),
		})
		if err == nil && n == 0 {
			return apierr.NotFound("table not found")
		}
		return tableNameError(err)
	})
	if err != nil {
		return nil, err
	}
	return apigen.UpdateTable204Response{}, nil
}

// DeleteTable 移除桌位。之後還有人要用的桌位不能移除。
func (h *Handler) DeleteTable(ctx context.Context, req apigen.DeleteTableRequestObject) (apigen.DeleteTableResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		// 和訂位用同一個鎖：檢查之後、移除之前不會有新的訂位分配到這張桌子。
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		busy, err := q.TableHasUpcomingHolds(ctx, req.Table)
		if err != nil {
			return fmt.Errorf("查詢桌位的訂位失敗：%w", err)
		}
		if busy {
			return apierr.Conflict("table_in_use", "table has upcoming reservations")
		}
		n, err := q.ArchiveTable(ctx, dbgen.ArchiveTableParams{ID: req.Table, LocationID: l.ID})
		if err == nil && n == 0 {
			return apierr.NotFound("table not found")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return apigen.DeleteTable204Response{}, nil
}

func tableNameError(err error) error {
	if database.ViolatesUnique(err, "dining_tables_name_key") {
		return apierr.Conflict("table_name_taken", "table name is already in use")
	}
	return err
}

func loadRules(ctx context.Context, tx pgx.Tx, l dbgen.Location) (rules, error) {
	zone, err := time.LoadLocation(l.Timezone)
	if err != nil {
		return rules{}, fmt.Errorf("門市的時區不正確：%w", err)
	}
	rows, err := dbgen.New(tx).ListOpeningHours(ctx, l.ID)
	if err != nil {
		return rules{}, fmt.Errorf("查詢營業時間失敗：%w", err)
	}
	r := rules{
		zone: zone, slot: time.Duration(l.SlotMinutes) * time.Minute,
		dining: time.Duration(l.DiningMinutes) * time.Minute, bookingDays: int(l.BookingDays),
	}
	for _, x := range rows {
		opens, err := minutes(x.OpensAt)
		if err != nil {
			return rules{}, err
		}
		closes, err := minutes(x.ClosesAt)
		if err != nil {
			return rules{}, err
		}
		r.hours = append(r.hours, openHours{time.Weekday(x.Weekday), opens, closes})
	}
	return r, nil
}

// minutes 把 HH:MM 換算成從午夜起算的分鐘數。
func minutes(clock string) (int, error) {
	t, err := time.Parse("15:04", clock)
	if err != nil {
		return 0, fmt.Errorf("營業時間格式不正確：%w", err)
	}
	return t.Hour()*60 + t.Minute(), nil
}

// floor 是門市的桌位，以及一段時間內的佔用情況。
type floor struct {
	tables []table
	holds  []dbgen.ListHoldsRow
}

// loadFloor 讀取桌位與 from 到 until 之間的佔用。
//
// 超過預計時間還沒離席的客人不知道會坐多久，當作從 now 起再坐一輪（dining），
// 接下來的時段才不會訂到還有人坐的桌子。更晚的時段不受影響，忘記按離席也不會一直訂不到。
func loadFloor(ctx context.Context, tx pgx.Tx, locationID uuid.UUID, from, until, now time.Time, dining time.Duration) (floor, error) {
	q := dbgen.New(tx)
	rows, err := q.ListTables(ctx, locationID)
	if err != nil {
		return floor{}, fmt.Errorf("查詢桌位失敗：%w", err)
	}
	var f floor
	for _, r := range rows {
		f.tables = append(f.tables, table{id: r.ID, name: r.Name, capacity: int(r.Capacity)})
	}
	f.holds, err = q.ListHolds(ctx, dbgen.ListHoldsParams{LocationID: locationID, FromTime: from, UntilTime: until})
	if err != nil {
		return floor{}, fmt.Errorf("查詢桌位佔用失敗：%w", err)
	}
	overdue, err := q.ListOverdueTables(ctx, dbgen.ListOverdueTablesParams{LocationID: locationID, Now: now})
	if err != nil {
		return floor{}, fmt.Errorf("查詢超時的桌位失敗：%w", err)
	}
	for _, id := range overdue {
		f.holds = append(f.holds, dbgen.ListHoldsRow{TableID: id, StartsAt: now, EndsAt: now.Add(dining)})
	}
	return f, nil
}

// free 是整段時間都沒有被佔用的桌子。
func (f floor) free(from, until time.Time) []table {
	busy := map[uuid.UUID]bool{}
	for _, h := range f.holds {
		if h.StartsAt.Before(until) && h.EndsAt.After(from) {
			busy[h.TableID] = true
		}
	}
	var out []table
	for _, t := range f.tables {
		if !busy[t.id] {
			out = append(out, t)
		}
	}
	return out
}
