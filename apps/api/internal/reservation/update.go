package reservation

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/mailer"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/token"
)

// UpdateReservation 修改還在等待的訂位：時間、人數、桌位與聯絡方式。
// 不用取消再重訂，桌子不會在中間被別人訂走，顧客手上的連結也還能用。
func (h *Handler) UpdateReservation(ctx context.Context, req apigen.UpdateReservationRequestObject) (apigen.UpdateReservationResponseObject, error) {
	var mail *mailer.Message
	b := req.Body
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		if err := q.LockReservation(ctx, req.Reservation); err != nil {
			return fmt.Errorf("鎖定訂位失敗：%w", err)
		}
		old, err := getReservation(ctx, q, l.ID, req.Reservation)
		if err != nil {
			return err
		}
		if old.Status != dbgen.ReservationStatusConfirmed {
			return errReservationClosed
		}
		r, err := loadRules(ctx, tx, l)
		if err != nil {
			return err
		}
		now := h.now()
		holdFrom, endsAt := b.StartsAt, old.EndsAt
		moved := !b.StartsAt.Equal(old.StartsAt)
		if moved {
			if !r.isSlot(b.StartsAt) || b.StartsAt.Before(r.staffBookableFrom(now)) {
				return errSlotUnavailable
			}
			endsAt = b.StartsAt.Add(r.dining)
		}

		var own []uuid.UUID
		if moved {
			// 先放開自己的桌子再找空桌，新的時間和原本的重疊時才能留在原桌。
			if err := q.ReleaseReservationTables(ctx, old.ID); err != nil {
				return fmt.Errorf("釋出桌位失敗：%w", err)
			}
		} else {
			if own, err = q.ListReservationTables(ctx, old.ID); err != nil {
				return fmt.Errorf("查詢訂位的桌位失敗：%w", err)
			}
			// 客人遲到時，桌子只要從現在開始空著就能換過去，訂位開始時有沒有人已經不重要。
			if now.After(b.StartsAt) && now.Before(endsAt) {
				holdFrom = now
			}
		}
		tables, err := pickTables(ctx, tx, l.ID, holdFrom, endsAt, now, r.dining, b.PartySize, false, tableIDs(b.TableIds), own)
		if err != nil {
			return err
		}
		// 桌子沒有換就完全不動，保留的時間才不會改變。
		if !sameTables(tables, own) {
			if err := q.ReleaseReservationTables(ctx, old.ID); err != nil {
				return fmt.Errorf("釋出桌位失敗：%w", err)
			}
			if err := q.HoldTables(ctx, dbgen.HoldTablesParams{
				BrandID: l.BrandID, LocationID: l.ID, ReservationID: old.ID, StartsAt: holdFrom, EndsAt: endsAt, TableIds: tables,
			}); err != nil {
				return fmt.Errorf("保留桌位失敗：%w", err)
			}
		}

		var hash []byte
		if b.Email != nil {
			info := mailInfo{to: *b.Email, brand: m.BrandName, location: l.Name, startsAt: b.StartsAt.In(r.zone), party: b.PartySize}
			switch {
			case old.GuestEmail == nil || *old.GuestEmail != *b.Email:
				// 新的 email 沒收過連結；換掉原本的，寄錯人時對方也不能再取消。
				var tok string
				tok, hash = token.New(l.BrandID)
				info.manageURL = h.manageURL(m.BrandSlug, tok)
				msg := confirmation(apigen.ZhTW, info)
				mail = &msg
			case moved || b.PartySize != int(old.PartySize):
				msg := changed(info)
				mail = &msg
			}
		}
		if err := q.UpdateReservation(ctx, dbgen.UpdateReservationParams{
			ID: old.ID, StartsAt: b.StartsAt, EndsAt: endsAt, PartySize: int32(b.PartySize),
			GuestName: b.Name, GuestPhone: b.Phone, GuestEmail: b.Email, Note: b.Note, TokenHash: hash,
		}); err != nil {
			return fmt.Errorf("修改訂位失敗：%w", err)
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	if mail != nil {
		h.send(ctx, *mail)
	}
	return apigen.UpdateReservation204Response{}, nil
}

// pickTables 決定保留哪些桌子：有指定就檢查能不能用，沒有就由系統分配。呼叫前要先鎖門市。
//
// own 是這筆訂位原本就保留的桌子，一律可以用。上一組客人坐超時的話看起來有人，但只改電話時不能因此被換到別桌。
func pickTables(ctx context.Context, tx pgx.Tx, locationID uuid.UUID, from, until, now time.Time, dining time.Duration, party int, onlineOnly bool, wanted, own []uuid.UUID) ([]uuid.UUID, error) {
	f, err := loadFloor(ctx, tx, locationID, from, until, now, dining)
	if err != nil {
		return nil, err
	}
	unused := f.free(from, until)
	var free []table // 維持原本的順序，系統分配的結果才會固定
	for _, t := range f.tables {
		if slices.Contains(unused, t) || slices.Contains(own, t.id) {
			free = append(free, t)
		}
	}
	if len(wanted) == 0 {
		preferred := slices.DeleteFunc(slices.Clone(free), func(t table) bool { return !t.online && !slices.Contains(own, t.id) })
		tables := assign(preferred, party)
		if tables == nil && !onlineOnly {
			tables = assign(free, party)
		}
		if tables == nil {
			return nil, apierr.Conflict("slot_full", "no table is available for this time")
		}
		ids := make([]uuid.UUID, 0, len(tables))
		for _, t := range tables {
			ids = append(ids, t.id)
		}
		return ids, nil
	}

	seats := 0
	for _, id := range wanted {
		byID := func(t table) bool { return t.id == id }
		if i := slices.IndexFunc(free, byID); i >= 0 {
			seats += free[i].capacity
			continue
		}
		if i := slices.IndexFunc(f.tables, byID); i >= 0 {
			return nil, apierr.Conflict("table_unavailable", "table is taken at this time").About(f.tables[i].name)
		}
		return nil, apierr.NotFound("table not found")
	}
	if seats < party {
		return nil, apierr.Invalid("tables_too_small", "the tables do not have enough seats")
	}
	return wanted, nil
}

func sameTables(a, b []uuid.UUID) bool {
	return len(a) == len(b) && !slices.ContainsFunc(a, func(id uuid.UUID) bool { return !slices.Contains(b, id) })
}

func tableIDs(ids *[]uuid.UUID) []uuid.UUID {
	if ids == nil {
		return nil
	}
	return *ids
}
