package reservation

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

// GetFloorPlan 回傳座位圖的大小與固定設施。
func (h *Handler) GetFloorPlan(ctx context.Context, req apigen.GetFloorPlanRequestObject) (apigen.GetFloorPlanResponseObject, error) {
	var plan apigen.FloorPlan
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) (err error) {
		plan, err = LoadFloorPlan(ctx, dbgen.New(tx), l)
		return err
	})
	if err != nil {
		return nil, err
	}
	return apigen.GetFloorPlan200JSONResponse(plan), nil
}

// LoadFloorPlan 讀取座位圖的大小與固定設施，門市現場的畫面也會用到。
func LoadFloorPlan(ctx context.Context, q *dbgen.Queries, l dbgen.Location) (apigen.FloorPlan, error) {
	rows, err := q.ListFloorFixtures(ctx, l.ID)
	if err != nil {
		return apigen.FloorPlan{}, fmt.Errorf("查詢固定設施失敗：%w", err)
	}
	plan := apigen.FloorPlan{
		Columns: int(l.FloorColumns), Rows: int(l.FloorRows), Fixtures: make([]apigen.FloorFixture, 0, len(rows)),
	}
	for _, r := range rows {
		plan.Fixtures = append(plan.Fixtures, apigen.FloorFixture{
			Label: r.Label, X: int(r.X), Y: int(r.Y), Width: int(r.Width), Height: int(r.Height),
		})
	}
	return plan, nil
}

// Placement 是桌位在座位圖上的位置。
func Placement(t dbgen.ListTablesRow) apigen.TablePlacement {
	// 資料庫的限制保證使用中的桌位四個欄位都有值。
	return apigen.TablePlacement{
		X: int(*t.PlanX), Y: int(*t.PlanY), Width: int(*t.PlanWidth), Height: int(*t.PlanHeight),
		Shape: apigen.TablePlacementShape(t.Shape),
	}
}

// UpdateFloorPlan 儲存整張座位圖，包含新增、修改與移除桌位。
func (h *Handler) UpdateFloorPlan(ctx context.Context, req apigen.UpdateFloorPlanRequestObject) (apigen.UpdateFloorPlanResponseObject, error) {
	b := req.Body
	if err := checkFloorPlan(*b); err != nil {
		return nil, err
	}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		// 先更新門市這一列，等於拿到和訂位、入座相同的鎖（LockLocation）：
		// 兩個人同時儲存時不會混在一起，檢查之後、移除之前也不會有新的訂位分配到要移除的桌子。
		if err := q.SetFloorSize(ctx, dbgen.SetFloorSizeParams{
			ID: l.ID, FloorColumns: int32(b.Plan.Columns), FloorRows: int32(b.Plan.Rows),
		}); err != nil {
			return fmt.Errorf("儲存座位圖大小失敗：%w", err)
		}
		if err := q.ClearFloorFixtures(ctx, l.ID); err != nil {
			return fmt.Errorf("清除固定設施失敗：%w", err)
		}
		for _, f := range b.Plan.Fixtures {
			if err := q.CreateFloorFixture(ctx, dbgen.CreateFloorFixtureParams{
				BrandID: m.BrandID, LocationID: l.ID, Label: f.Label,
				X: int32(f.X), Y: int32(f.Y), Width: int32(f.Width), Height: int32(f.Height),
			}); err != nil {
				return fmt.Errorf("儲存固定設施失敗：%w", err)
			}
		}
		if err := removeTables(ctx, q, l.ID, *b); err != nil {
			return err
		}
		if err := saveTables(ctx, q, m.BrandID, l.ID, b.Tables); err != nil {
			return err
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.UpdateFloorPlan204Response{}, nil
}

var errOutdated = apierr.Conflict("floor_plan_outdated", "tables were changed by someone else")

// removeTables 移除 RemovedTables，並確認其他桌位都在 Tables 裡：
// 編輯途中別人新增的桌位不能當成要移除，也不能留著和新的座位圖重疊。
func removeTables(ctx context.Context, q *dbgen.Queries, location uuid.UUID, in apigen.FloorPlanInput) error {
	current, err := q.ListTables(ctx, location)
	if err != nil {
		return fmt.Errorf("查詢桌位失敗：%w", err)
	}
	for _, t := range current {
		if slices.ContainsFunc(in.Tables, func(x apigen.Table) bool { return x.Id == t.ID }) {
			continue
		}
		if !slices.Contains(in.RemovedTables, t.ID) {
			return errOutdated
		}
		busy, err := q.TableHasUpcomingHolds(ctx, t.ID)
		if err != nil {
			return fmt.Errorf("查詢桌位的訂位失敗：%w", err)
		}
		if busy {
			return apierr.Conflict("table_in_use", "table is occupied or has upcoming reservations").About(t.Name)
		}
		if err := q.ArchiveTable(ctx, dbgen.ArchiveTableParams{ID: t.ID, LocationID: location}); err != nil {
			return fmt.Errorf("移除桌位失敗：%w", err)
		}
	}
	return nil
}

// saveTables 修改已經有的桌位，沒有的就新增。
func saveTables(ctx context.Context, q *dbgen.Queries, brand, location uuid.UUID, tables []apigen.Table) error {
	if err := q.ClearTableNames(ctx, location); err != nil {
		return fmt.Errorf("清除桌號失敗：%w", err)
	}
	for _, t := range tables {
		p := t.Placement
		n, err := q.UpdateTable(ctx, dbgen.UpdateTableParams{
			ID: t.Id, LocationID: location, Name: t.Name, Capacity: int32(t.Capacity), OnlineBookable: t.OnlineBookable, Shape: dbgen.TableShape(p.Shape),
			X: int32(p.X), Y: int32(p.Y), Width: int32(p.Width), Height: int32(p.Height),
		})
		if err == nil && n == 0 {
			err = q.CreateTable(ctx, dbgen.CreateTableParams{
				ID: t.Id, BrandID: brand, LocationID: location, Name: t.Name, Capacity: int32(t.Capacity), OnlineBookable: t.OnlineBookable, Shape: dbgen.TableShape(p.Shape),
				X: int32(p.X), Y: int32(p.Y), Width: int32(p.Width), Height: int32(p.Height),
			})
		}
		// 這個 id 用過了，但不是這家門市使用中的桌位：編輯途中被別人移除了。
		if database.ViolatesUnique(err, "dining_tables_pkey") {
			return errOutdated
		}
		if err != nil {
			return fmt.Errorf("儲存桌位失敗：%w", err)
		}
	}
	return nil
}

// checkFloorPlan 確認所有東西都在範圍內，而且桌位沒有重複或互相重疊。
func checkFloorPlan(in apigen.FloorPlanInput) error {
	inside := func(x, y, width, height int) bool {
		return x+width <= in.Plan.Columns && y+height <= in.Plan.Rows
	}
	for _, f := range in.Plan.Fixtures {
		if !inside(f.X, f.Y, f.Width, f.Height) {
			return apierr.Invalid("floor_plan_invalid", "a fixture is outside the floor plan")
		}
	}
	for i, t := range in.Tables {
		p := t.Placement
		if !inside(p.X, p.Y, p.Width, p.Height) {
			return apierr.Invalid("floor_plan_invalid", "a table is outside the floor plan")
		}
		for _, other := range in.Tables[:i] {
			o := other.Placement
			if t.Id == other.Id {
				return apierr.Invalid("floor_plan_invalid", "a table is listed more than once")
			}
			if t.Name == other.Name {
				return apierr.Conflict("table_name_taken", "table name is used more than once").About(t.Name)
			}
			if p.X < o.X+o.Width && o.X < p.X+p.Width && p.Y < o.Y+o.Height && o.Y < p.Y+p.Height {
				return apierr.Invalid("floor_plan_invalid", "tables overlap")
			}
		}
	}
	return nil
}
