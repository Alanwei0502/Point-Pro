package takeout

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/order"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/token"
)

// holdFor 是替顧客保留取餐時間多久，讓他去付款。
const holdFor = 15 * time.Minute

// PlaceOnlineTakeout 存下顧客點的內容並保留取餐時間。付清之後才成立訂單，見 Ready 與 Establish。
func (h *Handler) PlaceOnlineTakeout(ctx context.Context, req apigen.PlaceOnlineTakeoutRequestObject) (apigen.PlaceOnlineTakeoutResponseObject, error) {
	var tok string
	b := req.Body
	err := access.InShop(ctx, h.db, req.Brand, func(tx pgx.Tx, _ dbgen.PublicBrand) error {
		l, err := access.ShopLocation(ctx, tx, req.Location)
		if err != nil {
			return err
		}
		q := dbgen.New(tx)
		// 先鎖再計算張數：兩個人同時要最後一張時，後面的人會看到已經額滿。
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		items, err := json.Marshal(b.Items)
		if err != nil {
			return fmt.Errorf("轉換訂單內容失敗：%w", err)
		}
		var hash []byte
		tok, hash = token.FromRequest(l.BrandID, b.RequestId)
		// 要在檢查張數之前：重送時，名額正是被自己先前那一張佔用。
		switch existing, err := q.FindOnlineTakeout(ctx, hash); {
		case err == nil:
			return requireSame(existing, l.ID, items, *b)
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("查詢線上外帶失敗：%w", err)
		}

		quote, err := orderable(ctx, tx, l, b.Items, b.ExpectedTotal)
		if err != nil {
			return err
		}
		if b.ExpectedTotal == 0 {
			return apierr.Conflict("nothing_to_pay", "there is nothing to pay")
		}
		now := h.now()
		if err := requireRoom(ctx, q, l, b.PickupAt, uuid.Nil, now); err != nil {
			return err
		}
		if err := q.CreateOnlineTakeout(ctx, dbgen.CreateOnlineTakeoutParams{
			BrandID: l.BrandID, LocationID: l.ID, TokenHash: hash, Name: b.Name, Phone: b.Phone,
			PickupAt: b.PickupAt, StartAt: b.PickupAt.Add(-time.Duration(l.TakeoutLeadMinutes) * time.Minute), HoldUntil: now.Add(holdFor), Request: items, Quote: quote, Total: int32(b.ExpectedTotal),
		}); err != nil {
			return fmt.Errorf("建立線上外帶失敗：%w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.PlaceOnlineTakeout201JSONResponse{Token: tok}, nil
}

// requireSame 確認重送的內容和第一次相同。不同的話，顧客以為自己改了，其實成立的是舊的。
func requireSame(t dbgen.OnlineTakeout, locationID uuid.UUID, items []byte, b apigen.OnlineTakeoutInput) error {
	// 資料庫的 jsonb 會重新排列欄位，所以先轉成相同的格式再比較。
	var stored []apigen.OrderLineInput
	if err := json.Unmarshal(t.Request, &stored); err != nil {
		return fmt.Errorf("線上外帶 %s 的內容不正確：%w", t.ID, err)
	}
	before, err := json.Marshal(stored)
	if err != nil {
		return fmt.Errorf("轉換訂單內容失敗：%w", err)
	}
	if t.LocationID != locationID || t.Name != b.Name || t.Phone != b.Phone || !t.PickupAt.Equal(b.PickupAt) ||
		int(t.Total) != b.ExpectedTotal || !bytes.Equal(before, items) {
		return apierr.Conflict("duplicate_request", "request ID was used for another order")
	}
	return nil
}

// orderable 確認門市現在接受線上外帶，餐點都還能點而且沒有改價，回傳之後用來成立訂單的內容。
func orderable(ctx context.Context, tx pgx.Tx, l dbgen.Location, items []apigen.OrderLineInput, total int) ([]byte, error) {
	q := dbgen.New(tx)
	open, err := isOpen(ctx, q, l)
	if err != nil {
		return nil, err
	}
	if !open {
		return nil, apierr.Conflict("takeout_closed", "online takeout is not available at this location")
	}
	if err := order.RequireOnline(ctx, q, l.ID); err != nil {
		return nil, err
	}
	if err := order.RequireAccepting(ctx, q, l.ID); err != nil {
		return nil, err
	}
	return order.Quote(ctx, tx, l.ID, items, total)
}

// requireRoom 確認取餐時間還來得及準備，而且沒有額滿。excluding 是自己那一張，不算進去。
func requireRoom(ctx context.Context, q *dbgen.Queries, l dbgen.Location, pickupAt time.Time, excluding uuid.UUID, now time.Time) error {
	r, err := loadRules(ctx, q, l)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(r.times(now), pickupAt.Equal) {
		return apierr.Invalid("pickup_time_invalid", "this pickup time is not available")
	}
	taken, err := countTakeouts(ctx, q, l.ID, excluding, now)
	if err != nil {
		return err
	}
	if taken[pickupAt.Unix()] >= int64(l.TakeoutPerTime) {
		return apierr.Conflict("pickup_time_full", "this pickup time is full")
	}
	return nil
}

// countTakeouts 計算每個取餐時間有幾張，以 Unix 時間為鍵。
func countTakeouts(ctx context.Context, q *dbgen.Queries, locationID, excluding uuid.UUID, now time.Time) (map[int64]int64, error) {
	rows, err := q.CountTakeouts(ctx, dbgen.CountTakeoutsParams{LocationID: locationID, Excluding: excluding, Now: now})
	if err != nil {
		return nil, fmt.Errorf("計算取餐時間的張數失敗：%w", err)
	}
	taken := map[int64]int64{}
	for _, r := range rows {
		taken[r.PickupAt.Unix()] = r.Orders
	}
	return taken, nil
}

// Ready 在建立付款與扣款之前，確認這一張還能成立，回傳應付的金額。要先鎖住門市。
// 顧客去付款的那幾分鐘，餐點可能售完或改價、店家可能暫停接單；這時候還沒扣款，不用退。
func Ready(ctx context.Context, tx pgx.Tx, id uuid.UUID, now time.Time) (int, error) {
	q := dbgen.New(tx)
	row, err := q.GetOnlineTakeout(ctx, id)
	if err != nil {
		return 0, fmt.Errorf("查詢線上外帶失敗：%w", err)
	}
	t := row.OnlineTakeout
	if t.OrderID != nil {
		return 0, apierr.Conflict("already_paid", "already paid")
	}
	if row.Confirming { // 上一次付款的結果還不知道，再付一次可能會付兩次錢
		return 0, apierr.Conflict("payment_in_progress", "a LINE Pay payment is being confirmed")
	}
	var items []apigen.OrderLineInput
	if err := json.Unmarshal(t.Request, &items); err != nil {
		return 0, fmt.Errorf("線上外帶 %s 的內容不正確：%w", t.ID, err)
	}
	quote, err := orderable(ctx, tx, row.Location, items, int(t.Total))
	if err != nil {
		return 0, err
	}
	// 還在保留的，名額一直是他的。過期之後就和重新選一次相同。
	if !now.Before(t.HoldUntil) {
		if err := requireRoom(ctx, q, row.Location, t.PickupAt, t.ID, now); err != nil {
			return 0, err
		}
	}
	// 價格沒變，但名稱或選項可能改了，以最新的為準。
	if err := q.SetTakeoutQuote(ctx, dbgen.SetTakeoutQuoteParams{ID: t.ID, Quote: quote}); err != nil {
		return 0, fmt.Errorf("儲存訂單內容失敗：%w", err)
	}
	return int(t.Total), nil
}

// Establish 在扣款之後成立訂單。錢已經收了，所以不再檢查，照 Ready 存下的內容成立。要先鎖住門市。
// 已經該開始做的馬上印廚房單，其他的由 PrintLoop 在時間到時印。
func Establish(ctx context.Context, tx pgx.Tx, id uuid.UUID, now time.Time) (uuid.UUID, error) {
	q := dbgen.New(tx)
	row, err := q.GetOnlineTakeout(ctx, id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("查詢線上外帶失敗：%w", err)
	}
	t := row.OnlineTakeout
	orderID, err := order.CreateQuoted(ctx, tx, t.BrandID, t.LocationID, t.ID, t.Name, t.Quote)
	if err != nil {
		return uuid.Nil, err
	}
	if err := q.SetTakeoutOrder(ctx, dbgen.SetTakeoutOrderParams{ID: t.ID, OrderID: orderID}); err != nil {
		return uuid.Nil, fmt.Errorf("記錄成立的訂單失敗：%w", err)
	}
	if !now.Before(t.StartAt) {
		if err := printTicket(ctx, tx, t.BrandID, t.ID); err != nil {
			return uuid.Nil, err
		}
	}
	return orderID, nil
}

// InTakeout 由顧客的連結找出線上外帶，再於該品牌的交易裡執行 fn。
func InTakeout(ctx context.Context, db database.Beginner, raw string, fn func(tx pgx.Tx, t dbgen.GetOnlineTakeoutByTokenRow) error) error {
	missing := apierr.NotFound("order not found")
	brandID, hash, err := token.Parse(raw)
	if err != nil {
		return missing
	}
	return database.InBrand(ctx, db, brandID, func(tx pgx.Tx) error {
		t, err := dbgen.New(tx).GetOnlineTakeoutByToken(ctx, hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return missing
		}
		if err != nil {
			return fmt.Errorf("查詢線上外帶失敗：%w", err)
		}
		if t.Suspended { // 顧客頁暫停，連查看也不行
			return database.ErrBrandSuspended
		}
		return fn(tx, t)
	})
}

// progress 是成立之後做到哪裡。店員按錯退回一道時，會從可以取餐變回準備中。
func (h *Handler) progress(r dbgen.GetOnlineTakeoutByTokenRow) apigen.OnlineTakeoutStatus {
	switch {
	case r.OnlineTakeout.CancelledAt != nil:
		return apigen.ShopCancelled
	case !r.AwaitingPickup:
		return apigen.PickedUp
	case r.Cooked:
		return apigen.Ready
	case h.now().Before(r.OnlineTakeout.StartAt):
		return apigen.Accepted
	default:
		return apigen.Preparing
	}
}

// LookupOnlineTakeout 讓顧客查看自己的訂單與進度。
func (h *Handler) LookupOnlineTakeout(ctx context.Context, req apigen.LookupOnlineTakeoutRequestObject) (apigen.LookupOnlineTakeoutResponseObject, error) {
	var res apigen.LookupOnlineTakeout200JSONResponse
	err := InTakeout(ctx, h.db, req.Body.Token, func(tx pgx.Tx, r dbgen.GetOnlineTakeoutByTokenRow) (err error) {
		t := r.OnlineTakeout
		res = apigen.LookupOnlineTakeout200JSONResponse{
			BrandName: r.BrandName, Location: apigen.Location{Slug: r.LocationSlug, Name: r.LocationName}, TimeZone: r.Timezone,
			PickupAt: t.PickupAt, HeldUntil: t.HoldUntil, Name: t.Name, Total: int(t.Total),
			CancelReason: t.CancelReason, Refunded: r.Refunded,
		}
		if t.OrderID != nil {
			number := int(*r.Number)
			res.Status, res.Number = h.progress(r), &number
			res.Items, err = order.Items(ctx, tx, *t.OrderID)
			return err
		}
		switch {
		case r.Confirming:
			res.Status = apigen.Paying
		case h.now().Before(t.HoldUntil):
			res.Status = apigen.Unpaid
		default:
			res.Status = apigen.Expired
		}
		res.Items, err = order.QuotedItems(t.Quote)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
