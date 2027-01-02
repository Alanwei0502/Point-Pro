package offline

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/audit"
	"github.com/Alanwei0502/takotable/apps/api/internal/bill"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/device"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/order"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/visit"
)

// upload 是正在收下的一筆紀錄。row 隨著處理填上對象與對不上的原因，最後存起來。
type upload struct {
	tx       pgx.Tx
	q        *dbgen.Queries
	device   dbgen.GetDeviceRow
	location dbgen.Location
	in       apigen.OfflineRecordInput
	at       time.Time
	row      dbgen.CreateOfflineRecordParams
}

// UploadOfflineRecord 收下一筆離線紀錄。錢已經收了、餐也做了，所以對不上時標出原因，不拒絕。
func (h *Handler) UploadOfflineRecord(ctx context.Context, req apigen.UploadOfflineRecordRequestObject) (apigen.UploadOfflineRecordResponseObject, error) {
	in := *req.Body
	apply, err := actionOf(in)
	if err != nil {
		return nil, err
	}
	var issue *dbgen.OfflineIssue
	err = device.InDevice(ctx, h.db, func(tx pgx.Tx, d dbgen.GetDeviceRow) error {
		q := dbgen.New(tx)
		// 兩個分頁同時上傳同一筆時要排隊，後面的才查得到前面的。
		if err := q.LockLocation(ctx, d.LocationID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		issue, err = q.FindOfflineRecord(ctx, in.Id)
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("查詢離線紀錄失敗：%w", err)
		}
		l, err := q.GetLocation(ctx, d.LocationID)
		if err != nil {
			return fmt.Errorf("查詢門市失敗：%w", err)
		}
		u := &upload{tx: tx, q: q, device: d, location: l, in: in, at: happenedAt(in.At, in.SentAt, time.Now(), d.CreatedAt)}
		u.row = dbgen.CreateOfflineRecordParams{
			ID: in.Id, BrandID: l.BrandID, LocationID: l.ID, Operator: in.Operator, HappenedAt: u.at, Tables: []string{},
		}
		if err := apply(ctx, u); err != nil {
			return err
		}
		issue = u.row.Issue
		if err := q.CreateOfflineRecord(ctx, u.row); err != nil {
			return fmt.Errorf("儲存離線紀錄失敗：%w", err)
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.UploadOfflineRecord200JSONResponse{Issue: (*apigen.OfflineIssue)(issue)}, nil
}

// happenedAt 修正平板的時鐘：差多少由上傳當下的兩邊時間算出來。
// 平板可能在恢復連線時才校正時鐘，這樣算出來仍然會是未來，或早到這台還沒有綁定；這時當作現在。
func happenedAt(at, sentAt, now, bound time.Time) time.Time {
	at = at.Add(now.Sub(sentAt))
	if at.After(now) || at.Before(bound) {
		return now
	}
	return at
}

// actionOf 決定這一筆要做什麼，並檢查規格寫不出來的條件。
func actionOf(in apigen.OfflineRecordInput) (func(context.Context, *upload) error, error) {
	var found []func(context.Context, *upload) error
	one := func(a, b bool) bool { return a != b }
	valid := true
	if in.Seat != nil {
		found = append(found, seat)
	}
	if in.Order != nil {
		found = append(found, place)
		valid = one(in.Order.VisitId != nil, in.Order.CustomerName != nil)
	}
	if in.Cancel != nil {
		found = append(found, cancel)
	}
	if p := in.Pay; p != nil {
		found = append(found, pay)
		off := p.Discount != nil && p.Discount.Amount > 0
		valid = one(p.VisitId != nil, p.OrderId != nil) && (p.Total > 0 || off) && p.ServiceCharge <= p.Total &&
			(p.Discount == nil || p.Discount.Amount >= 0)
	}
	if in.Close != nil {
		found = append(found, leave)
		valid = one(in.Close.VisitId != nil, in.Close.OrderId != nil)
	}
	if len(found) != 1 || !valid {
		return nil, apierr.Invalid("invalid_request", "the offline record is not valid")
	}
	return found[0], nil
}

func (u *upload) flag(issue dbgen.OfflineIssue) { u.row.Issue = &issue }

// flagDue 標出和應付金額對不上。
func (u *upload) flagDue(issue dbgen.OfflineIssue, due int) {
	u.flag(issue)
	n := int32(due)
	u.row.Due = &n
}

func seat(ctx context.Context, u *upload) error {
	in := u.in.Seat
	u.row.Kind, u.row.VisitID = dbgen.OfflineRecordKindSeat, &u.in.Id
	names, err := u.q.ListTableNames(ctx, dbgen.ListTableNamesParams{LocationID: u.location.ID, Ids: in.TableIds})
	if err != nil {
		return fmt.Errorf("查詢桌位失敗：%w", err)
	}
	distinct := map[uuid.UUID]bool{}
	for _, id := range in.TableIds {
		distinct[id] = true
	}
	if len(names) != len(distinct) {
		return apierr.NotFound("table not found")
	}
	u.row.Tables = names
	seated, err := visit.SeatPast(ctx, u.tx, u.location, visit.Past{
		ID: u.in.Id, TableIDs: in.TableIds, PartySize: in.PartySize, ServiceChargePercent: in.ServiceChargePercent, At: u.at,
	})
	if err == nil && !seated {
		u.flag(dbgen.OfflineIssueTableTaken)
	}
	return err
}

func place(ctx context.Context, u *upload) error {
	in := u.in.Order
	u.row.Kind, u.row.VisitID = dbgen.OfflineRecordKindOrder, in.VisitId
	if in.VisitId != nil {
		v, err := u.q.LockVisit(ctx, dbgen.LockVisitParams{ID: *in.VisitId, LocationID: u.location.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apierr.NotFound("visit not found")
		}
		if err != nil {
			return fmt.Errorf("鎖定來客失敗：%w", err)
		}
		state, err := order.StateOf(ctx, u.q, in.VisitId, nil)
		switch {
		case err != nil:
			return err
		case v.LeftAt != nil:
			u.flag(dbgen.OfflineIssueVisitEnded)
		case state.Paid || state.PartlyPaid:
			u.flag(dbgen.OfflineIssueAlreadyPaid)
		case state.Split:
			if err := order.RemoveShares(ctx, u.q, *in.VisitId); err != nil {
				return err
			}
		}
	} else {
		u.row.OrderID = &u.in.Id
	}
	return order.RecordPast(ctx, u.tx, order.Past{
		BrandID: u.location.BrandID, LocationID: u.location.ID, ID: u.in.Id, VisitID: in.VisitId, CustomerName: in.CustomerName,
		PlacedBy: u.in.Operator, At: u.at, Lines: in.Lines,
	})
}

func cancel(ctx context.Context, u *upload) error {
	in := u.in.Cancel
	u.row.Kind = dbgen.OfflineRecordKindCancel
	item, err := u.q.FindOfflineItem(ctx, dbgen.FindOfflineItemParams{ID: in.LineId, LocationID: u.location.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return apierr.NotFound("order item not found")
	}
	if err != nil {
		return fmt.Errorf("查詢訂單品項失敗：%w", err)
	}
	if in.Quantity > int(item.Quantity-item.CancelledQuantity) {
		return apierr.Invalid("quantity_exceeded", "quantity exceeds what was ordered")
	}
	// 內用看整組來客，外帶看那一張訂單。
	if u.row.VisitID = item.VisitID; item.VisitID == nil {
		u.row.OrderID = &item.OrderID
	}
	state, err := order.StateOf(ctx, u.q, u.row.VisitID, u.row.OrderID)
	if err != nil {
		return err
	}
	if state.Paid || state.PartlyPaid { // 收了錢之後金額就固定了，這一道照樣算在裡面
		u.flag(dbgen.OfflineIssueAlreadyPaid)
		return nil
	}
	if state.Split {
		if err := order.RemoveShares(ctx, u.q, *item.VisitID); err != nil {
			return err
		}
	}
	if err := u.q.CancelServedItem(ctx, dbgen.CancelServedItemParams{ID: item.ID, Quantity: int32(in.Quantity)}); err != nil {
		return fmt.Errorf("取消訂單品項失敗：%w", err)
	}
	// 名字是離線時自己選的，沒有驗證過，所以寫明是離線；識別碼用裝置的。
	return audit.Record(ctx, u.tx, access.Member{ID: u.device.ID, BrandID: u.location.BrandID, DisplayName: u.in.Operator + "（離線）"},
		audit.OrderItemCancelled, audit.Detail{
			"item": item.Name, "quantity": strconv.Itoa(in.Quantity), "order": strconv.Itoa(int(item.Number)), "location": u.location.Name,
		})
}

func pay(ctx context.Context, u *upload) error {
	in := u.in.Pay
	total := int32(in.Total)
	u.row.Kind, u.row.VisitID, u.row.OrderID, u.row.Total = dbgen.OfflineRecordKindPay, in.VisitId, in.OrderId, &total
	due, paid, err := bill.CollectPast(ctx, u.tx, u.location, bill.Past{
		ID: u.in.Id, VisitID: in.VisitId, OrderID: in.OrderId, Total: in.Total, ServiceCharge: in.ServiceCharge,
		Discount: in.Discount, Cashier: u.in.Operator, At: u.at,
	})
	switch {
	case err != nil:
		return err
	case paid:
		u.flagDue(dbgen.OfflineIssueAlreadyPaid, due)
	case due != in.Total:
		u.flagDue(dbgen.OfflineIssueAmountDiffers, due)
	}
	return nil
}

// leave 是內用的離席，或外帶已經拿走。
func leave(ctx context.Context, u *upload) error {
	in := u.in.Close
	u.row.Kind, u.row.VisitID, u.row.OrderID = dbgen.OfflineRecordKindClose, in.VisitId, in.OrderId
	if in.VisitId != nil {
		due, err := visit.LeavePast(ctx, u.tx, u.location.ID, *in.VisitId, u.at)
		if err == nil && due != nil {
			u.flagDue(dbgen.OfflineIssueAmountDiffers, *due)
		}
		return err
	}
	o, err := order.Takeout(ctx, u.tx, u.location.ID, *in.OrderId)
	if err != nil {
		return err
	}
	if err := u.q.SetPickedUp(ctx, o.Id); err != nil {
		return fmt.Errorf("更新取餐的狀態失敗：%w", err)
	}
	if err := u.q.ServeWholeOrder(ctx, o.Id); err != nil {
		return fmt.Errorf("更新上菜的狀態失敗：%w", err)
	}
	return nil
}
