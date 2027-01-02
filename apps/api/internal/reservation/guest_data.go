package reservation

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/audit"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// SearchGuestData 找出一位顧客在整個品牌留下的個資。顧客要求查詢時，管理者照著這份回覆。
func (h *Handler) SearchGuestData(ctx context.Context, req apigen.SearchGuestDataRequestObject) (apigen.SearchGuestDataResponseObject, error) {
	var res apigen.SearchGuestData200JSONResponse
	err := h.withGuest(ctx, req.Brand, req.Body.Phone, func(tx pgx.Tx, _ access.Member, key string) (err error) {
		res, err = guestRecords(ctx, dbgen.New(tx), key, h.now())
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// EraseGuestData 依顧客的要求清空個資。還在進行的不刪：店員會找不到今晚要來的人。
func (h *Handler) EraseGuestData(ctx context.Context, req apigen.EraseGuestDataRequestObject) (apigen.EraseGuestDataResponseObject, error) {
	var res apigen.EraseGuestData200JSONResponse
	err := h.withGuest(ctx, req.Brand, req.Body.Phone, func(tx pgx.Tx, m access.Member, key string) error {
		q := dbgen.New(tx)
		// 先鎖再檢查：檢查之後才入座或付款的話，會清掉正在用的資料。
		if err := q.LockGuestReservations(ctx, key); err != nil {
			return fmt.Errorf("鎖定訂位失敗：%w", err)
		}
		if err := q.LockGuestTakeouts(ctx, key); err != nil {
			return fmt.Errorf("鎖定線上外帶失敗：%w", err)
		}
		records, err := guestRecords(ctx, q, key, h.now())
		if err != nil {
			return err
		}
		if len(records) == 0 {
			return nil // 重複送出，或兩個人同時刪除
		}
		if slices.ContainsFunc(records, func(r apigen.GuestRecord) bool { return r.Active }) {
			return apierr.Conflict("guest_active", "the guest still has an active reservation or takeout")
		}
		reservations, err := q.EraseGuestReservations(ctx, key)
		if err != nil {
			return fmt.Errorf("清除訂位個資失敗：%w", err)
		}
		takeouts, err := q.EraseGuestTakeouts(ctx, key)
		if err != nil {
			return fmt.Errorf("清除線上外帶個資失敗：%w", err)
		}
		if err := q.EraseCancelReasons(ctx); err != nil {
			return fmt.Errorf("清除操作紀錄的取消原因失敗：%w", err)
		}
		res = apigen.EraseGuestData200JSONResponse{Reservations: int(reservations), Takeouts: int(takeouts)}
		return audit.Record(ctx, tx, m, audit.GuestDataErased, audit.Detail{
			"reservations": strconv.FormatInt(reservations, 10), "takeouts": strconv.FormatInt(takeouts, 10),
		})
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// withGuest 確認是管理者，並把電話換成資料庫比對用的最後九碼。
func (h *Handler) withGuest(ctx context.Context, brand, phone string, fn func(tx pgx.Tx, m access.Member, key string) error) error {
	return access.InBrand(ctx, h.db, brand, func(tx pgx.Tx, m access.Member) error {
		if err := m.RequireAdmin(); err != nil {
			return err
		}
		key := phoneDigits(phone)
		if key == "" {
			return apierr.Invalid("invalid_request", "phone has no digits")
		}
		return fn(tx, m, key[max(0, len(key)-9):])
	})
}

func guestRecords(ctx context.Context, q *dbgen.Queries, key string, now time.Time) ([]apigen.GuestRecord, error) {
	reservations, err := q.ListGuestReservations(ctx, dbgen.ListGuestReservationsParams{PhoneKey: key, Now: now})
	if err != nil {
		return nil, fmt.Errorf("查詢顧客的訂位失敗：%w", err)
	}
	takeouts, err := q.ListGuestTakeouts(ctx, dbgen.ListGuestTakeoutsParams{PhoneKey: key, Now: now})
	if err != nil {
		return nil, fmt.Errorf("查詢顧客的線上外帶失敗：%w", err)
	}
	records := make([]apigen.GuestRecord, 0, len(reservations)+len(takeouts))
	for _, r := range reservations {
		records = append(records, apigen.GuestRecord{
			Kind: apigen.GuestRecordKindReservation, LocationName: r.LocationName, TimeZone: r.Timezone, At: r.StartsAt,
			Name: r.GuestName, Phone: r.GuestPhone, Email: r.GuestEmail, Note: r.Note, Active: r.Active,
		})
	}
	for _, t := range takeouts {
		record := apigen.GuestRecord{
			Kind: apigen.GuestRecordKindTakeout, LocationName: t.LocationName, TimeZone: t.Timezone, At: t.PickupAt,
			Name: t.Name, Phone: t.Phone, Active: t.Active,
		}
		if t.Number != nil {
			number := int(*t.Number)
			record.OrderNumber = &number
		}
		records = append(records, record)
	}
	slices.SortStableFunc(records, func(a, b apigen.GuestRecord) int { return b.At.Compare(a.At) })
	return records, nil
}
