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
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/live"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/mailer"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/token"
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
		endsAt := old.EndsAt
		moved := !b.StartsAt.Equal(old.StartsAt)
		if moved {
			if !r.isSlot(b.StartsAt) || b.StartsAt.Before(r.staffBookableFrom(now)) {
				return errSlotUnavailable
			}
			endsAt = b.StartsAt.Add(r.dining)
		}

		var own []uuid.UUID
		if !moved {
			if own, err = q.ListReservationTables(ctx, old.ID); err != nil {
				return fmt.Errorf("查詢訂位的桌位失敗：%w", err)
			}
		}
		// 先放開自己的桌子再找空桌，才能留在原桌或只換其中一張。
		if err := q.ReleaseReservationTables(ctx, old.ID); err != nil {
			return fmt.Errorf("釋出桌位失敗：%w", err)
		}
		tables, err := pickTables(ctx, tx, l.ID, b.StartsAt, endsAt, now, r.dining, b.PartySize, tableIDs(b.TableIds), own)
		if err != nil {
			return err
		}
		if err := q.HoldTables(ctx, dbgen.HoldTablesParams{
			BrandID: l.BrandID, LocationID: l.ID, ReservationID: old.ID, StartsAt: b.StartsAt, EndsAt: endsAt, TableIds: tables,
		}); err != nil {
			return fmt.Errorf("保留桌位失敗：%w", err)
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
// own 是這筆訂位在同一段時間原本就保留的桌子。上一組客人坐超時的話看起來有人，但只改電話時不能因此被換到別桌。
func pickTables(ctx context.Context, tx pgx.Tx, locationID uuid.UUID, from, until, now time.Time, dining time.Duration, party int, wanted, own []uuid.UUID) ([]uuid.UUID, error) {
	f, err := loadFloor(ctx, tx, locationID, from, until, now, dining)
	if err != nil {
		return nil, err
	}
	free := f.free(from, until)
	for _, t := range f.tables {
		if slices.Contains(own, t.id) && !slices.Contains(free, t) {
			free = append(free, t)
		}
	}
	if len(wanted) == 0 {
		tables := assign(free, party)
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

func tableIDs(ids *[]uuid.UUID) []uuid.UUID {
	if ids == nil {
		return nil
	}
	return *ids
}
