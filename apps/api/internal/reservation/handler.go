// Package reservation 處理營業規則、桌位與訂位。
package reservation

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/live"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/token"
)

// maxOnlineParty 是線上訂位的人數上限，更多人請顧客打電話，由成員代訂。要和 openapi.yaml 一致。
const maxOnlineParty = 12

// 同一個 email 在一家門市最多有幾筆還沒到的線上訂位。
// 每次訂位都會寄確認信，所以連取消的也要限制，否則反覆訂位再取消就能一直寄信給別人。
const (
	maxActivePerEmail = 3
	maxTotalPerEmail  = 6
)

// Handler 處理訂位相關的 API。
type Handler struct {
	db   database.Beginner
	mail Mailer
	// siteURL 是產品首頁的網址，用來組出品牌子網域的連結。
	siteURL url.URL
	now     func() time.Time
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner, mail Mailer, siteURL url.URL) *Handler {
	return &Handler{db: db, mail: mail, siteURL: siteURL, now: time.Now}
}

// booking 是建立訂位需要的內容，顧客線上訂位與成員代訂共用。
type booking struct {
	startsAt           time.Time
	party              int
	name, phone, note  string
	email              *string
	brandSlug, brand   string
	allowedOnlineRules bool // 顧客要遵守提前時間的限制，成員不用
}

// GetBookingDay 列出某一天的時段，以及指定人數還坐不坐得下。
func (h *Handler) GetBookingDay(ctx context.Context, req apigen.GetBookingDayRequestObject) (apigen.GetBookingDayResponseObject, error) {
	var res apigen.GetBookingDay200JSONResponse
	err := access.InShop(ctx, h.db, req.Brand, func(tx pgx.Tx, brand dbgen.PublicBrand) error {
		location, err := access.ShopLocation(ctx, tx, req.Location)
		if err != nil {
			return err
		}
		r, err := loadRules(ctx, tx, location)
		if err != nil {
			return err
		}
		now := h.now()
		first, last := r.onlineRange(now)
		date := first
		if req.Params.Date != nil {
			date = dayOf(req.Params.Date.Time)
		}
		res = apigen.GetBookingDay200JSONResponse{
			BrandName: brand.Name, LocationName: location.Name, TimeZone: location.Timezone, MaxPartySize: maxOnlineParty,
			Date: toDate(date), FirstDate: toDate(first), LastDate: toDate(last), Slots: []apigen.BookingSlot{},
		}
		slots := r.slotsOn(date)
		if len(slots) == 0 {
			return nil
		}
		f, err := loadFloor(ctx, tx, location.ID, slots[0], slots[len(slots)-1].Add(r.dining), now, r.dining)
		if err != nil {
			return err
		}
		for _, s := range slots {
			res.Slots = append(res.Slots, apigen.BookingSlot{
				StartsAt:  s,
				Available: r.onlineBookable(s, now) && assign(f.free(s, s.Add(r.dining)), req.Params.PartySize) != nil,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// CreateGuestReservation 是顧客線上訂位。
func (h *Handler) CreateGuestReservation(ctx context.Context, req apigen.CreateGuestReservationRequestObject) (apigen.CreateGuestReservationResponseObject, error) {
	var tok string
	var info mailInfo
	b := req.Body
	email := b.Email
	err := access.InShop(ctx, h.db, req.Brand, func(tx pgx.Tx, brand dbgen.PublicBrand) error {
		location, err := access.ShopLocation(ctx, tx, req.Location)
		if err != nil {
			return err
		}
		tok, info, err = h.book(ctx, tx, location, booking{
			startsAt: b.StartsAt, party: b.PartySize, name: b.Name, phone: b.Phone, email: &email, note: b.Note,
			brandSlug: brand.Slug, brand: brand.Name, allowedOnlineRules: true,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	h.send(ctx, confirmation(b.Locale, info))
	return apigen.CreateGuestReservation201JSONResponse{Token: tok}, nil
}

// CreateReservation 是成員代訂，例如顧客打電話來。
func (h *Handler) CreateReservation(ctx context.Context, req apigen.CreateReservationRequestObject) (apigen.CreateReservationResponseObject, error) {
	var info mailInfo
	b := req.Body
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, location dbgen.Location) (err error) {
		_, info, err = h.book(ctx, tx, location, booking{
			startsAt: b.StartsAt, party: b.PartySize, name: b.Name, phone: b.Phone, email: b.Email, note: b.Note,
			brandSlug: m.BrandSlug, brand: m.BrandName,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	if b.Email != nil {
		h.send(ctx, confirmation(apigen.ZhTW, info))
	}
	return apigen.CreateReservation201Response{}, nil
}

// book 分配桌位並寫入訂位。
func (h *Handler) book(ctx context.Context, tx pgx.Tx, location dbgen.Location, b booking) (string, mailInfo, error) {
	var info mailInfo
	q := dbgen.New(tx)
	// 先鎖再讀空桌：兩個人同時訂最後一張桌子時，後面的人會看到桌子已經被訂走。
	if err := q.LockLocation(ctx, location.ID); err != nil {
		return "", info, fmt.Errorf("鎖定門市失敗：%w", err)
	}
	r, err := loadRules(ctx, tx, location)
	if err != nil {
		return "", info, err
	}
	now := h.now()
	if !r.isSlot(b.startsAt) || b.startsAt.Before(now.Add(-r.slot)) || (b.allowedOnlineRules && !r.onlineBookable(b.startsAt, now)) {
		return "", info, apierr.Invalid("slot_unavailable", "this time cannot be booked")
	}
	if b.allowedOnlineRules {
		n, err := q.CountUpcomingReservations(ctx, dbgen.CountUpcomingReservationsParams{
			LocationID: location.ID, AfterTime: now, Email: *b.email,
		})
		if err != nil {
			return "", info, fmt.Errorf("查詢這個 email 的訂位失敗：%w", err)
		}
		if n.Active >= maxActivePerEmail || n.Total >= maxTotalPerEmail {
			return "", info, apierr.TooManyRequests("too many upcoming reservations for this email")
		}
	}
	endsAt := b.startsAt.Add(r.dining)
	f, err := loadFloor(ctx, tx, location.ID, b.startsAt, endsAt, now, r.dining)
	if err != nil {
		return "", info, err
	}
	tables := assign(f.free(b.startsAt, endsAt), b.party)
	if tables == nil {
		return "", info, apierr.Conflict("slot_full", "no table is available for this time")
	}

	tok, hash := token.New(location.BrandID)
	id, err := q.CreateReservation(ctx, dbgen.CreateReservationParams{
		BrandID: location.BrandID, LocationID: location.ID, TokenHash: hash, StartsAt: b.startsAt, EndsAt: endsAt,
		PartySize: int32(b.party), GuestName: b.name, GuestPhone: b.phone, GuestEmail: b.email, Note: b.note,
	})
	if err != nil {
		return "", info, fmt.Errorf("建立訂位失敗：%w", err)
	}
	ids := make([]uuid.UUID, 0, len(tables))
	for _, t := range tables {
		ids = append(ids, t.id)
	}
	if err := q.HoldTables(ctx, dbgen.HoldTablesParams{
		BrandID: location.BrandID, LocationID: location.ID, ReservationID: id, StartsAt: b.startsAt, EndsAt: endsAt, TableIds: ids,
	}); err != nil {
		return "", info, fmt.Errorf("保留桌位失敗：%w", err)
	}
	if err := live.Publish(ctx, q, location.ID); err != nil {
		return "", info, err
	}
	if b.email != nil {
		info.to = *b.email
	}
	info.brand, info.location = b.brand, location.Name
	info.startsAt, info.party = b.startsAt.In(r.zone), b.party
	manage := h.siteURL
	manage.Host = b.brandSlug + "." + manage.Host
	info.manageURL = manage.JoinPath("r", tok).String()
	return tok, info, nil
}

// LookupReservation 讓顧客用確認信的連結查看訂位。
func (h *Handler) LookupReservation(ctx context.Context, req apigen.LookupReservationRequestObject) (apigen.LookupReservationResponseObject, error) {
	var res apigen.LookupReservation200JSONResponse
	err := h.byToken(ctx, req.Body.Token, func(_ *dbgen.Queries, r dbgen.GetReservationByTokenRow) error {
		res = apigen.LookupReservation200JSONResponse{
			BrandName: r.BrandName, LocationName: r.LocationName, TimeZone: r.Timezone, StartsAt: r.StartsAt,
			PartySize: int(r.PartySize), Name: r.GuestName, Status: apigen.ReservationStatus(r.Status),
			Cancellable: h.guestCanCancel(r),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// CancelGuestReservation 是顧客自己取消，開始時間之前都可以。
func (h *Handler) CancelGuestReservation(ctx context.Context, req apigen.CancelGuestReservationRequestObject) (apigen.CancelGuestReservationResponseObject, error) {
	err := h.byToken(ctx, req.Body.Token, func(q *dbgen.Queries, r dbgen.GetReservationByTokenRow) error {
		if !h.guestCanCancel(r) {
			return errReservationClosed
		}
		return closeReservation(ctx, q, r.ID, dbgen.ReservationStatusCancelled)
	})
	if err != nil {
		return nil, err
	}
	return apigen.CancelGuestReservation204Response{}, nil
}

func (h *Handler) guestCanCancel(r dbgen.GetReservationByTokenRow) bool {
	return r.Status == dbgen.ReservationStatusConfirmed && h.now().Before(r.StartsAt)
}

func (h *Handler) byToken(ctx context.Context, raw string, fn func(q *dbgen.Queries, r dbgen.GetReservationByTokenRow) error) error {
	brandID, hash, err := token.Parse(raw)
	if err != nil {
		return apierr.NotFound("reservation not found")
	}
	return database.InBrand(ctx, h.db, brandID, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		r, err := q.GetReservationByToken(ctx, hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return apierr.NotFound("reservation not found")
		}
		if err != nil {
			return fmt.Errorf("查詢訂位失敗：%w", err)
		}
		return fn(q, r)
	})
}

// ListReservations 列出某一天的訂位；沒有指定日期就是門市當地的今天。
func (h *Handler) ListReservations(ctx context.Context, req apigen.ListReservationsRequestObject) (apigen.ListReservationsResponseObject, error) {
	var res apigen.ListReservations200JSONResponse
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, location dbgen.Location) error {
		r, err := loadRules(ctx, tx, location)
		if err != nil {
			return err
		}
		date := dayOf(h.now().In(r.zone))
		if req.Params.Date != nil {
			date = dayOf(req.Params.Date.Time)
		}
		rows, err := dbgen.New(tx).ListReservations(ctx, dbgen.ListReservationsParams{
			LocationID: location.ID, FromTime: date.at(0, r.zone), UntilTime: date.addDays(1).at(0, r.zone),
		})
		if err != nil {
			return fmt.Errorf("查詢訂位失敗：%w", err)
		}
		res = apigen.ListReservations200JSONResponse{
			Date: toDate(date), TimeZone: location.Timezone,
			Slots: append([]time.Time{}, r.slotsOn(date)...), Reservations: []apigen.Reservation{},
		}
		for _, x := range rows {
			res.Reservations = append(res.Reservations, apigen.Reservation{
				Id: x.ID, Status: apigen.ReservationStatus(x.Status), StartsAt: x.StartsAt, EndsAt: x.EndsAt,
				PartySize: int(x.PartySize), Name: x.GuestName, Phone: x.GuestPhone, Email: x.GuestEmail, Note: x.Note, Tables: x.TableNames,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// CancelReservation 是門市取消訂位，有留 email 的顧客會收到通知。
func (h *Handler) CancelReservation(ctx context.Context, req apigen.CancelReservationRequestObject) (apigen.CancelReservationResponseObject, error) {
	var info mailInfo
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, location dbgen.Location) error {
		q := dbgen.New(tx)
		r, err := getReservation(ctx, q, location.ID, req.Reservation)
		if err != nil {
			return err
		}
		if err := closeReservation(ctx, q, r.ID, dbgen.ReservationStatusCancelled); err != nil {
			return err
		}
		if r.GuestEmail == nil {
			return nil
		}
		zone, err := time.LoadLocation(location.Timezone)
		if err != nil {
			return fmt.Errorf("門市的時區不正確：%w", err)
		}
		info = mailInfo{
			to: *r.GuestEmail, brand: m.BrandName, location: location.Name,
			startsAt: r.StartsAt.In(zone), party: int(r.PartySize),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if info.to != "" {
		h.send(ctx, cancellation(info))
	}
	return apigen.CancelReservation204Response{}, nil
}

// MarkNoShow 標記顧客沒有到，桌位會釋出。開始時間之前不能標記。
func (h *Handler) MarkNoShow(ctx context.Context, req apigen.MarkNoShowRequestObject) (apigen.MarkNoShowResponseObject, error) {
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, location dbgen.Location) error {
		q := dbgen.New(tx)
		r, err := getReservation(ctx, q, location.ID, req.Reservation)
		if err != nil {
			return err
		}
		if h.now().Before(r.StartsAt) {
			return apierr.Conflict("reservation_not_started", "reservation has not started yet")
		}
		return closeReservation(ctx, q, r.ID, dbgen.ReservationStatusNoShow)
	})
	if err != nil {
		return nil, err
	}
	return apigen.MarkNoShow204Response{}, nil
}

var errReservationClosed = apierr.Conflict("reservation_closed", "reservation is no longer active")

func getReservation(ctx context.Context, q *dbgen.Queries, locationID, id uuid.UUID) (dbgen.GetReservationRow, error) {
	r, err := q.GetReservation(ctx, dbgen.GetReservationParams{ID: id, LocationID: locationID})
	if errors.Is(err, pgx.ErrNoRows) {
		return r, apierr.NotFound("reservation not found")
	}
	if err != nil {
		return r, fmt.Errorf("查詢訂位失敗：%w", err)
	}
	return r, nil
}

// closeReservation 結束還在等待的訂位並釋出桌位。
func closeReservation(ctx context.Context, q *dbgen.Queries, id uuid.UUID, status dbgen.ReservationStatus) error {
	locationID, err := q.CloseReservation(ctx, dbgen.CloseReservationParams{ID: id, Status: status})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errReservationClosed
		}
		return fmt.Errorf("更新訂位失敗：%w", err)
	}
	if err := q.ReleaseReservationTables(ctx, id); err != nil {
		return fmt.Errorf("釋出桌位失敗：%w", err)
	}
	return live.Publish(ctx, q, locationID)
}

// inLocation 確認成員能存取這家門市，再執行 fn。
func (h *Handler) inLocation(ctx context.Context, brand, location string, fn func(tx pgx.Tx, m access.Member, l dbgen.Location) error) error {
	return access.InBrand(ctx, h.db, brand, func(tx pgx.Tx, m access.Member) error {
		l, err := m.Location(ctx, tx, location)
		if err != nil {
			return err
		}
		return fn(tx, m, l)
	})
}

func toDate(d day) openapi_types.Date { return openapi_types.Date{Time: d.at(0, time.UTC)} }
