// Package waitlist 處理候位：客滿時在店裡等空桌的客人。
//
// 候位不保留桌子，也不強制照順序入座，由店員決定先帶誰。入座之後就是來客（見 visit）。
package waitlist

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/token"
)

// Expiry 是登記之後多久算結束。打烊時忘了移除的，隔天開店就不會再列出；
// 號碼也以這段時間為準，中間沒有人候位就重新從 1 開始，所以不用依門市的時區在午夜歸零。
const Expiry = 12 * time.Hour

var errClosed = apierr.Conflict("waitlist_closed", "the party is no longer waiting")

// Handler 處理候位的 API。
type Handler struct {
	db  database.Beginner
	now func() time.Time
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner) *Handler {
	return &Handler{db: db, now: time.Now}
}

// ListWaitlist 列出正在候位的客人。
func (h *Handler) ListWaitlist(ctx context.Context, req apigen.ListWaitlistRequestObject) (apigen.ListWaitlistResponseObject, error) {
	res := apigen.ListWaitlist200JSONResponse{Entries: []apigen.WaitlistEntry{}}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		rows, err := dbgen.New(tx).ListWaitlist(ctx, dbgen.ListWaitlistParams{LocationID: l.ID, Since: h.now().Add(-Expiry)})
		if err != nil {
			return fmt.Errorf("查詢候位失敗：%w", err)
		}
		res.GuestsCanJoin = l.GuestWaitlistOpen
		for _, r := range rows {
			res.Entries = append(res.Entries, toEntry(r))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// JoinWaitlist 是店員登記候位。
func (h *Handler) JoinWaitlist(ctx context.Context, req apigen.JoinWaitlistRequestObject) (apigen.JoinWaitlistResponseObject, error) {
	var res apigen.JoinWaitlist201JSONResponse
	b := req.Body
	p := party{request: b.RequestId, name: b.Name, size: b.PartySize}
	if b.Phone != nil {
		p.phone = *b.Phone
	}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		e, _, err := h.join(ctx, dbgen.New(tx), l, p)
		if err != nil {
			return err
		}
		res = apigen.JoinWaitlist201JSONResponse(toEntry(e))
		// 默默沿用先前的內容，店員會以為人數改成功了。
		if e.LocationID != l.ID || e.GuestName != p.name || e.GuestPhone != p.phone || int(e.PartySize) != p.size {
			return apierr.Conflict("already_registered", "an earlier attempt was registered with different details")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// party 是要登記的一組客人。
type party struct {
	request     uuid.UUID // 送出的識別碼，重送時相同
	name, phone string
	size        int
	guest       bool // 顧客自己登記，要多檢查幾件事
}

// join 取號並加入候位；重送時回傳先前那一組。token 是顧客查看進度的憑證。
func (h *Handler) join(ctx context.Context, q *dbgen.Queries, l dbgen.Location, p party) (e dbgen.WaitlistEntry, tok string, err error) {
	// 號碼是目前最大的加一，兩個人同時登記時要排隊。
	if err := q.LockLocation(ctx, l.ID); err != nil {
		return e, "", fmt.Errorf("鎖定門市失敗：%w", err)
	}
	tok, hash := token.FromRequest(l.BrandID, p.request)
	e, err = q.FindWaitlistEntry(ctx, hash)
	switch {
	case err == nil:
		if e.ClosedAt != nil && !p.guest {
			return e, "", errClosed
		}
		return e, tok, nil // 顧客會看到進度頁，已經結束的話那裡會寫
	case !errors.Is(err, pgx.ErrNoRows):
		return e, "", fmt.Errorf("查詢先前的候位失敗：%w", err)
	}
	if p.guest {
		if err := h.guestMayJoin(ctx, q, l, p.phone); err != nil {
			return e, "", err
		}
	}
	e, err = q.JoinWaitlist(ctx, dbgen.JoinWaitlistParams{
		BrandID: l.BrandID, LocationID: l.ID, TokenHash: hash, PartySize: int32(p.size), GuestName: p.name, GuestPhone: p.phone,
		Since: h.now().Add(-Expiry),
	})
	if err != nil {
		return e, "", fmt.Errorf("加入候位失敗：%w", err)
	}
	return e, tok, live.Publish(ctx, q, l.ID)
}

// CallWaitlistEntry 是叫號。再叫一次會重新計算過了多久。
func (h *Handler) CallWaitlistEntry(ctx context.Context, req apigen.CallWaitlistEntryRequestObject) (apigen.CallWaitlistEntryResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		n, err := q.CallWaitlistEntry(ctx, dbgen.CallWaitlistEntryParams{ID: req.Entry, LocationID: l.ID, Since: h.now().Add(-Expiry)})
		if err != nil {
			return fmt.Errorf("叫號失敗：%w", err)
		}
		if n == 0 {
			return notWaiting(ctx, q, l.ID, req.Entry)
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.CallWaitlistEntry204Response{}, nil
}

// RemoveWaitlistEntry 移除不等了或叫了沒來的客人。
func (h *Handler) RemoveWaitlistEntry(ctx context.Context, req apigen.RemoveWaitlistEntryRequestObject) (apigen.RemoveWaitlistEntryResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		if err := Close(ctx, q, l.ID, req.Entry, h.now()); err != nil {
			return err
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.RemoveWaitlistEntry204Response{}, nil
}

// Close 結束候位並清除稱呼與電話。已經結束的回傳 waitlist_closed：
// 條件寫在 UPDATE 裡，兩個人同時處理同一組時，後面的會等前面的完成，只有一邊成功。
func Close(ctx context.Context, q *dbgen.Queries, location, id uuid.UUID, now time.Time) error {
	n, err := q.CloseWaitlistEntry(ctx, dbgen.CloseWaitlistEntryParams{ID: id, LocationID: location, Since: now.Add(-Expiry)})
	if err != nil {
		return fmt.Errorf("結束候位失敗：%w", err)
	}
	if n == 0 {
		return notWaiting(ctx, q, location, id)
	}
	return nil
}

// notWaiting 分辨是已經結束，還是這家門市沒有這一組。
func notWaiting(ctx context.Context, q *dbgen.Queries, location, id uuid.UUID) error {
	ok, err := q.WaitlistEntryExists(ctx, dbgen.WaitlistEntryExistsParams{ID: id, LocationID: location})
	if err != nil {
		return fmt.Errorf("查詢候位失敗：%w", err)
	}
	if !ok {
		return apierr.NotFound("waitlist entry not found")
	}
	return errClosed
}

func toEntry(e dbgen.WaitlistEntry) apigen.WaitlistEntry {
	entry := apigen.WaitlistEntry{
		Id: e.ID, Number: int(e.Number), Name: e.GuestName, PartySize: int(e.PartySize), JoinedAt: e.CreatedAt, CalledAt: e.CalledAt,
	}
	if e.GuestPhone != "" {
		entry.Phone = &e.GuestPhone
	}
	return entry
}
