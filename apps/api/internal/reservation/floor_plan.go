package reservation

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/live"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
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

// Placement 是桌位在座位圖上的位置，還沒擺放時是 nil。
func Placement(t dbgen.ListTablesRow) *apigen.TablePlacement {
	// 資料庫的限制保證四個欄位同時有值或同時沒有。
	if t.PlanX == nil {
		return nil
	}
	return &apigen.TablePlacement{
		X: int(*t.PlanX), Y: int(*t.PlanY), Width: int(*t.PlanWidth), Height: int(*t.PlanHeight),
		Shape: apigen.TablePlacementShape(t.Shape),
	}
}

// UpdateFloorPlan 儲存整張座位圖。
func (h *Handler) UpdateFloorPlan(ctx context.Context, req apigen.UpdateFloorPlanRequestObject) (apigen.UpdateFloorPlanResponseObject, error) {
	b := req.Body
	if err := checkFloorPlan(*b); err != nil {
		return nil, err
	}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		// 先更新門市這一列：兩個人同時儲存時，後面的人會等前面的 commit，不會混在一起。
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
		if err := q.ClearTablePlacements(ctx, l.ID); err != nil {
			return fmt.Errorf("清除桌位的位置失敗：%w", err)
		}
		for _, t := range b.Tables {
			p := t.Placement
			// 編輯的同時桌位被別人移除時不會更新到任何一列，本來就不用擺了。
			if err := q.PlaceTable(ctx, dbgen.PlaceTableParams{
				ID: t.Id, LocationID: l.ID, Shape: dbgen.TableShape(p.Shape),
				X: int32(p.X), Y: int32(p.Y), Width: int32(p.Width), Height: int32(p.Height),
			}); err != nil {
				return fmt.Errorf("儲存桌位的位置失敗：%w", err)
			}
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.UpdateFloorPlan204Response{}, nil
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
	seen := map[uuid.UUID]bool{}
	for i, t := range in.Tables {
		p := t.Placement
		if !inside(p.X, p.Y, p.Width, p.Height) {
			return apierr.Invalid("floor_plan_invalid", "a table is outside the floor plan")
		}
		if seen[t.Id] {
			return apierr.Invalid("floor_plan_invalid", "a table is placed more than once")
		}
		seen[t.Id] = true
		for _, other := range in.Tables[:i] {
			o := other.Placement
			if p.X < o.X+o.Width && o.X < p.X+p.Width && p.Y < o.Y+o.Height && o.Y < p.Y+p.Height {
				return apierr.Invalid("floor_plan_invalid", "tables overlap")
			}
		}
	}
	return nil
}
