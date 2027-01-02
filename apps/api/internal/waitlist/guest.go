package waitlist

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/audit"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/order"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/token"
)

// maxGuestParty 和線上訂位相同，人更多的要由店員安排。openapi.yaml 也有同樣的上限。
const maxGuestParty = 12

// SetGuestWaitlist 開放或停止顧客自己登記。店員就可以操作：要看現場才知道該不該收。
func (h *Handler) SetGuestWaitlist(ctx context.Context, req apigen.SetGuestWaitlistRequestObject) (apigen.SetGuestWaitlistResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		n, err := q.SetGuestWaitlist(ctx, dbgen.SetGuestWaitlistParams{ID: l.ID, Open: req.Body.Open})
		if err != nil {
			return fmt.Errorf("儲存顧客候位的設定失敗：%w", err)
		}
		if n == 0 {
			return nil // 另一台裝置剛剛按過
		}
		if err := audit.Record(ctx, tx, m, audit.GuestWaitlistSet, audit.Detail{"location": l.Name, "enabled": strconv.FormatBool(req.Body.Open)}); err != nil {
			return err
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetGuestWaitlist204Response{}, nil
}

// GetShopWaitlist 讓顧客在登記之前知道有沒有開放、有幾組在等。
func (h *Handler) GetShopWaitlist(ctx context.Context, req apigen.GetShopWaitlistRequestObject) (apigen.GetShopWaitlistResponseObject, error) {
	var res apigen.GetShopWaitlist200JSONResponse
	err := access.InShop(ctx, h.db, req.Brand, func(tx pgx.Tx, brand dbgen.PublicBrand) error {
		l, err := access.ShopLocation(ctx, tx, req.Location)
		if err != nil {
			return err
		}
		waiting, err := dbgen.New(tx).CountWaitlist(ctx, dbgen.CountWaitlistParams{LocationID: l.ID, Since: h.now().Add(-Expiry)})
		if err != nil {
			return fmt.Errorf("查詢候位的組數失敗：%w", err)
		}
		res = apigen.GetShopWaitlist200JSONResponse{
			BrandName: brand.Name, LocationName: l.Name, Open: l.GuestWaitlistOpen, Waiting: int(waiting), MaxPartySize: maxGuestParty,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// JoinShopWaitlist 是顧客自己登記候位。
func (h *Handler) JoinShopWaitlist(ctx context.Context, req apigen.JoinShopWaitlistRequestObject) (apigen.JoinShopWaitlistResponseObject, error) {
	var res apigen.JoinShopWaitlist201JSONResponse
	b := req.Body
	err := access.InShop(ctx, h.db, req.Brand, func(tx pgx.Tx, _ dbgen.PublicBrand) error {
		l, err := access.ShopLocation(ctx, tx, req.Location)
		if err != nil {
			return err
		}
		_, res.Token, err = h.join(ctx, dbgen.New(tx), l, party{request: b.RequestId, name: b.Name, phone: b.Phone, size: b.PartySize, guest: true})
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// guestMayJoin 確認顧客可以自己登記。要在鎖住門市之後呼叫，同一支電話同時送出兩次才擋得住。
func (h *Handler) guestMayJoin(ctx context.Context, q *dbgen.Queries, l dbgen.Location, phone string) error {
	if !l.GuestWaitlistOpen {
		return apierr.Conflict("waitlist_unavailable", "the location does not accept guests joining by themselves")
	}
	// 店裡看不到就不能說已經登記，否則客人會一直等下去。
	if err := order.RequireOnline(ctx, q, l.ID); err != nil {
		return err
	}
	waiting, err := q.PhoneIsWaiting(ctx, dbgen.PhoneIsWaitingParams{LocationID: l.ID, Since: h.now().Add(-Expiry), Phone: phone})
	if err != nil {
		return fmt.Errorf("查詢這支電話是否在候位失敗：%w", err)
	}
	if waiting {
		return apierr.Conflict("already_waiting", "this phone number is already on the waitlist")
	}
	return nil
}

// LookupWaitlistEntry 讓顧客查看自己的進度。不回傳稱呼與電話：這一頁用不到。
func (h *Handler) LookupWaitlistEntry(ctx context.Context, req apigen.LookupWaitlistEntryRequestObject) (apigen.LookupWaitlistEntryResponseObject, error) {
	var res apigen.LookupWaitlistEntry200JSONResponse
	err := h.byToken(ctx, req.Body.Token, func(_ *dbgen.Queries, e dbgen.GetWaitlistProgressRow) error {
		res = apigen.LookupWaitlistEntry200JSONResponse{
			BrandName: e.BrandName, LocationName: e.LocationName, LocationSlug: e.LocationSlug,
			Number: int(e.Number), PartySize: int(e.PartySize), Status: statusOf(e), Ahead: int(e.Ahead),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func statusOf(e dbgen.GetWaitlistProgressRow) apigen.WaitlistProgressStatus {
	switch {
	case e.VisitID != nil:
		return apigen.WaitlistSeated
	case !e.Waiting:
		return apigen.WaitlistClosed
	case e.CalledAt != nil:
		return apigen.WaitlistCalled
	}
	return apigen.WaitlistWaiting
}

// CancelWaitlistEntry 是顧客自己取消。
func (h *Handler) CancelWaitlistEntry(ctx context.Context, req apigen.CancelWaitlistEntryRequestObject) (apigen.CancelWaitlistEntryResponseObject, error) {
	err := h.byToken(ctx, req.Body.Token, func(q *dbgen.Queries, e dbgen.GetWaitlistProgressRow) error {
		err := Close(ctx, q, e.LocationID, e.ID, h.now())
		if err == nil {
			return live.Publish(ctx, q, e.LocationID)
		}
		if !errors.Is(err, errClosed) {
			return err
		}
		// 已經結束了。店員可能在這之間帶入座，所以要重新讀取才知道是哪一種。
		_, hash, err := token.Parse(req.Body.Token)
		if err != nil {
			return err
		}
		if e, err = h.progress(ctx, q, hash); err != nil {
			return err
		}
		if e.VisitID != nil {
			return errClosed
		}
		return nil // 重複取消，或店員先移除了
	})
	if err != nil {
		return nil, err
	}
	return apigen.CancelWaitlistEntry204Response{}, nil
}

func (h *Handler) byToken(ctx context.Context, raw string, fn func(q *dbgen.Queries, e dbgen.GetWaitlistProgressRow) error) error {
	brandID, hash, err := token.Parse(raw)
	if err != nil {
		return apierr.NotFound("waitlist entry not found")
	}
	return database.InBrand(ctx, h.db, brandID, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		e, err := h.progress(ctx, q, hash)
		if err != nil {
			return err
		}
		return fn(q, e)
	})
}

func (h *Handler) progress(ctx context.Context, q *dbgen.Queries, hash []byte) (dbgen.GetWaitlistProgressRow, error) {
	e, err := q.GetWaitlistProgress(ctx, dbgen.GetWaitlistProgressParams{TokenHash: hash, Since: h.now().Add(-Expiry)})
	if errors.Is(err, pgx.ErrNoRows) {
		return e, apierr.NotFound("waitlist entry not found")
	}
	if err != nil {
		return e, fmt.Errorf("查詢候位進度失敗：%w", err)
	}
	return e, nil
}
