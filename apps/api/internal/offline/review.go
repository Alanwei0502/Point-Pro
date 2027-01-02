package offline

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/audit"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/device"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// ListUnconfirmed 列出對不上、還沒有人處理的離線紀錄，以及離線收銀機是不是還沒連回來。
func (h *Handler) ListUnconfirmed(ctx context.Context, req apigen.ListUnconfirmedRequestObject) (apigen.ListUnconfirmedResponseObject, error) {
	res := apigen.ListUnconfirmed200JSONResponse{Records: []apigen.UnconfirmedRecord{}}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		rows, err := q.ListUnconfirmed(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢待確認的離線紀錄失敗：%w", err)
		}
		res.TimeZone = l.Timezone
		for _, r := range rows {
			res.Records = append(res.Records, apigen.UnconfirmedRecord{
				Id: r.ID, Kind: apigen.UnconfirmedRecordKind(r.Kind), Issue: apigen.OfflineIssue(r.Issue), At: r.HappenedAt, Operator: r.Operator,
				Total: number(r.Total), Due: number(r.Due), Tables: r.TableNames, VisitId: r.VisitID, Seated: r.Seated,
				OrderNumber: number(r.OrderNumber), CustomerName: r.CustomerName,
			})
		}
		register, err := q.GetOfflineRegister(ctx, l.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("查詢離線收銀機失敗：%w", err)
		}
		if register.Missing {
			res.MissingRegister = &register.Name
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func number(n *int32) *int {
	if n == nil {
		return nil
	}
	v := int(*n)
	return &v
}

// ResolveOfflineRecord 標示處理好了。要不要退錢、換桌由人決定，這裡只留下誰確認過。
func (h *Handler) ResolveOfflineRecord(ctx context.Context, req apigen.ResolveOfflineRecordRequestObject) (apigen.ResolveOfflineRecordResponseObject, error) {
	var denied error
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		var approver string
		var err error
		approver, denied, err = device.Approve(ctx, tx, l.ID, *req.Body)
		if err != nil || denied != nil {
			return err
		}
		q := dbgen.New(tx)
		rows, err := q.ListUnconfirmed(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢待確認的離線紀錄失敗：%w", err)
		}
		// 兩個人同時按時，後面的那一個這裡查不到。
		if _, err := q.ResolveOfflineRecord(ctx, dbgen.ResolveOfflineRecordParams{ID: req.Record, LocationID: l.ID}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apierr.NotFound("offline record not found or already resolved")
			}
			return fmt.Errorf("標示離線紀錄處理好了失敗：%w", err)
		}
		detail := audit.Detail{"approver": approver, "location": l.Name}
		for _, r := range rows {
			if r.ID == req.Record {
				detail["issue"], detail["subject"] = string(r.Issue), strings.Join(r.TableNames, "、")
				if r.OrderNumber != nil {
					detail["subject"] = "#" + strconv.Itoa(int(*r.OrderNumber))
				}
			}
		}
		if err := live.Publish(ctx, q, l.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, m, audit.OfflineRecordResolved, detail)
	})
	if err := errors.Join(err, denied); err != nil {
		return nil, err
	}
	return apigen.ResolveOfflineRecord204Response{}, nil
}
