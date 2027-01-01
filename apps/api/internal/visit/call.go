package visit

import (
	"context"
	"fmt"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/audit"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/live"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/order"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
)

// callsOf 是這組客人還沒處理的呼叫，先按的排前面。
func callsOf(ctx context.Context, tx pgx.Tx, visitID uuid.UUID) ([]apigen.StaffCall, error) {
	rows, err := dbgen.New(tx).ListVisitCalls(ctx, visitID)
	if err != nil {
		return nil, fmt.Errorf("查詢呼叫店員失敗：%w", err)
	}
	calls := make([]apigen.StaffCall, 0, len(rows))
	for _, c := range rows {
		calls = append(calls, apigen.StaffCall{Kind: apigen.StaffCallKind(c.Kind), CalledAt: c.CalledAt})
	}
	return calls, nil
}

// CallStaff 是客人用手機呼叫店員。只是通知，不改變訂單與帳單。
func (h *Handler) CallStaff(ctx context.Context, req apigen.CallStaffRequestObject) (apigen.CallStaffResponseObject, error) {
	err := access.InVisit(ctx, h.db, req.Body.Token, func(tx pgx.Tx, brandID uuid.UUID, v dbgen.GetVisitByTokenRow) error {
		q := dbgen.New(tx)
		if !v.StaffCallsEnabled {
			return apierr.Conflict("staff_calls_disabled", "the location does not accept calls")
		}
		// 和結帳、離席用同一個鎖，才不會剛離席又多一筆沒有人會處理的呼叫。
		locked, err := q.LockVisit(ctx, dbgen.LockVisitParams{ID: v.ID, LocationID: v.LocationID})
		if err != nil {
			return fmt.Errorf("鎖定來客失敗：%w", err)
		}
		if locked.LeftAt != nil {
			return errEnded
		}
		if req.Body.Kind == apigen.Checkout {
			s, err := order.StateOf(ctx, q, &v.ID, nil)
			if err != nil {
				return err
			}
			if s.Paid { // 拆帳付了一部分時，其他人仍然要結帳
				return s.RequireUnpaid()
			}
		}
		// 店裡看不到就不能說已經通知，否則客人會一直等下去。
		if err := order.RequireOnline(ctx, q, v.LocationID); err != nil {
			return err
		}
		if err := q.CallStaff(ctx, dbgen.CallStaffParams{BrandID: brandID, VisitID: v.ID, Kind: dbgen.StaffCallKind(req.Body.Kind)}); err != nil {
			return fmt.Errorf("呼叫店員失敗：%w", err)
		}
		return live.Publish(ctx, q, v.LocationID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.CallStaff204Response{}, nil
}

// AnswerStaffCall 是店員標記已經處理。別人先處理過也算成功：結果一樣是沒有人在等。
func (h *Handler) AnswerStaffCall(ctx context.Context, req apigen.AnswerStaffCallRequestObject) (apigen.AnswerStaffCallResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		v, err := getVisit(ctx, tx, l.ID, req.Visit)
		if err != nil {
			return err
		}
		q := dbgen.New(tx)
		if err := q.AnswerCall(ctx, dbgen.AnswerCallParams{VisitID: v.ID, Kind: dbgen.StaffCallKind(req.Kind)}); err != nil {
			return fmt.Errorf("標記呼叫已經處理失敗：%w", err)
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.AnswerStaffCall204Response{}, nil
}

// GetStaffCallSetting 查看客人能不能用手機呼叫店員。
func (h *Handler) GetStaffCallSetting(ctx context.Context, req apigen.GetStaffCallSettingRequestObject) (apigen.GetStaffCallSettingResponseObject, error) {
	var res apigen.GetStaffCallSetting200JSONResponse
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(_ pgx.Tx, _ access.Member, l dbgen.Location) error {
		res.Enabled = l.StaffCallsEnabled
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SetStaffCallSetting 設定客人能不能用手機呼叫店員。
func (h *Handler) SetStaffCallSetting(ctx context.Context, req apigen.SetStaffCallSettingRequestObject) (apigen.SetStaffCallSettingResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		if err := dbgen.New(tx).SetStaffCalls(ctx, dbgen.SetStaffCallsParams{ID: l.ID, Enabled: req.Body.Enabled}); err != nil {
			return fmt.Errorf("儲存呼叫店員的設定失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.StaffCallsSet, audit.Detail{"location": l.Name, "enabled": strconv.FormatBool(req.Body.Enabled)})
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetStaffCallSetting204Response{}, nil
}
