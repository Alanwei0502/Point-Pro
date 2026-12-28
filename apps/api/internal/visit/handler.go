// Package visit 處理來客：入座、點餐 QR code 與離席。
package visit

import (
	"context"
	"errors"
	"fmt"
	"net/url"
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

// Handler 處理來客的 API。
type Handler struct {
	db      database.Beginner
	siteURL url.URL
	now     func() time.Time
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner, siteURL url.URL) *Handler {
	return &Handler{db: db, siteURL: siteURL, now: time.Now}
}

// GetFloor 回傳門市目前的桌位與用餐中的來客。
func (h *Handler) GetFloor(ctx context.Context, req apigen.GetFloorRequestObject) (apigen.GetFloorResponseObject, error) {
	var res apigen.GetFloor200JSONResponse
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		tables, err := q.ListTables(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢桌位失敗：%w", err)
		}
		s, err := loadSeating(ctx, q, l.ID, h.now())
		if err != nil {
			return err
		}
		visits, err := q.ListActiveVisits(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢來客失敗：%w", err)
		}
		res = apigen.GetFloor200JSONResponse{
			TimeZone: l.Timezone, Tables: make([]apigen.FloorTable, 0, len(tables)), Visits: make([]apigen.VisitSummary, 0, len(visits)),
		}
		for _, t := range tables {
			table := apigen.FloorTable{Id: t.ID, Name: t.Name, Capacity: int(t.Capacity)}
			if id, ok := s.occupied[t.ID]; ok {
				table.VisitId = &id
			}
			if at, ok := s.next[t.ID]; ok {
				table.NextReservationAt = &at
			}
			res.Tables = append(res.Tables, table)
		}
		for _, v := range visits {
			res.Visits = append(res.Visits, apigen.VisitSummary{
				Id: v.ID, PartySize: int(v.PartySize), SeatedAt: v.SeatedAt, GuestName: v.GuestName,
				PendingQuantity: int(v.Pending), Total: int(v.Total),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// seating 是桌位目前的狀態：誰坐著，以及現在或接下來的訂位。
type seating struct {
	occupied map[uuid.UUID]uuid.UUID
	next     map[uuid.UUID]time.Time
}

func loadSeating(ctx context.Context, q *dbgen.Queries, locationID uuid.UUID, now time.Time) (seating, error) {
	s := seating{occupied: map[uuid.UUID]uuid.UUID{}, next: map[uuid.UUID]time.Time{}}
	occupied, err := q.ListOccupiedTables(ctx, locationID)
	if err != nil {
		return s, fmt.Errorf("查詢使用中的桌位失敗：%w", err)
	}
	for _, o := range occupied {
		s.occupied[o.TableID] = o.VisitID
	}
	next, err := q.ListNextReservations(ctx, dbgen.ListNextReservationsParams{LocationID: locationID, Now: now})
	if err != nil {
		return s, fmt.Errorf("查詢接下來的訂位失敗：%w", err)
	}
	for _, n := range next {
		s.next[n.TableID] = n.StartsAt
	}
	return s, nil
}

// SeatVisit 讓客人入座，可以是現場客或已經訂位的客人。
func (h *Handler) SeatVisit(ctx context.Context, req apigen.SeatVisitRequestObject) (apigen.SeatVisitResponseObject, error) {
	var id uuid.UUID
	b := req.Body
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) (err error) {
		q := dbgen.New(tx)
		// 和訂位用同一個鎖，桌位的分配全部排隊。
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		if b.ReservationId != nil {
			if err := seatReservation(ctx, q, l.ID, *b.ReservationId); err != nil {
				return err
			}
		}
		now := h.now()
		periods, err := freeUntil(ctx, q, l, now, b.TableIds)
		if err != nil {
			return err
		}
		id, err = q.CreateVisit(ctx, dbgen.CreateVisitParams{
			BrandID: m.BrandID, LocationID: l.ID, ReservationID: b.ReservationId, PartySize: int32(b.PartySize), SeatedAt: now,
		})
		if err != nil {
			return fmt.Errorf("建立來客失敗：%w", err)
		}
		for table, until := range periods {
			if err := q.HoldTableForVisit(ctx, dbgen.HoldTableForVisitParams{
				BrandID: m.BrandID, LocationID: l.ID, TableID: table, VisitID: id, StartsAt: now, EndsAt: until,
			}); err != nil {
				return fmt.Errorf("佔用桌位失敗：%w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.SeatVisit201JSONResponse{Id: id}, nil
}

// seatReservation 把訂位標記為已入座，並放開原本保留的桌位：成員可以改安排別的桌子。
func seatReservation(ctx context.Context, q *dbgen.Queries, locationID, id uuid.UUID) error {
	if _, err := q.GetReservation(ctx, dbgen.GetReservationParams{ID: id, LocationID: locationID}); errors.Is(err, pgx.ErrNoRows) {
		return apierr.NotFound("reservation not found")
	} else if err != nil {
		return fmt.Errorf("查詢訂位失敗：%w", err)
	}
	if _, err := q.CloseReservation(ctx, dbgen.CloseReservationParams{ID: id, Status: dbgen.ReservationStatusSeated}); errors.Is(err, pgx.ErrNoRows) {
		return apierr.Conflict("reservation_closed", "reservation is no longer active")
	} else if err != nil {
		return fmt.Errorf("更新訂位失敗：%w", err)
	}
	if err := q.ReleaseReservationTables(ctx, id); err != nil {
		return fmt.Errorf("釋出桌位失敗：%w", err)
	}
	return nil
}

// freeUntil 確認桌子現在都可以坐，並決定各自佔用到什麼時候：
// 預計的用餐時間，但不會蓋過同一張桌子接下來的訂位。
func freeUntil(ctx context.Context, q *dbgen.Queries, l dbgen.Location, now time.Time, ids []uuid.UUID) (map[uuid.UUID]time.Time, error) {
	tables, err := q.ListTables(ctx, l.ID)
	if err != nil {
		return nil, fmt.Errorf("查詢桌位失敗：%w", err)
	}
	known := map[uuid.UUID]bool{}
	for _, t := range tables {
		known[t.ID] = true
	}
	s, err := loadSeating(ctx, q, l.ID, now)
	if err != nil {
		return nil, err
	}
	until := map[uuid.UUID]time.Time{}
	for _, id := range ids {
		if !known[id] {
			return nil, apierr.NotFound("table not found")
		}
		if _, ok := s.occupied[id]; ok {
			return nil, apierr.Conflict("table_occupied", "table is occupied")
		}
		until[id] = now.Add(time.Duration(l.DiningMinutes) * time.Minute)
		if next, ok := s.next[id]; ok && next.Before(until[id]) {
			if !next.After(now) {
				return nil, apierr.Conflict("table_reserved", "table is held for a reservation")
			}
			until[id] = next
		}
	}
	return until, nil
}

// GetVisit 回傳來客與所有訂單。
func (h *Handler) GetVisit(ctx context.Context, req apigen.GetVisitRequestObject) (apigen.GetVisitResponseObject, error) {
	var res apigen.GetVisit200JSONResponse
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		v, err := getVisit(ctx, tx, l.ID, req.Visit)
		if err != nil {
			return err
		}
		orders, err := order.OfVisit(ctx, tx, v.ID)
		if err != nil {
			return err
		}
		res = apigen.GetVisit200JSONResponse{
			Id: v.ID, TimeZone: l.Timezone, PartySize: int(v.PartySize), SeatedAt: v.SeatedAt, LeftAt: v.LeftAt, GuestName: v.GuestName,
			Tables: v.TableNames, Orders: orders, Total: order.Total(orders),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func getVisit(ctx context.Context, tx pgx.Tx, locationID, id uuid.UUID) (dbgen.GetVisitRow, error) {
	v, err := dbgen.New(tx).GetVisit(ctx, dbgen.GetVisitParams{ID: id, LocationID: locationID})
	if errors.Is(err, pgx.ErrNoRows) {
		return v, apierr.NotFound("visit not found")
	}
	if err != nil {
		return v, fmt.Errorf("查詢來客失敗：%w", err)
	}
	return v, nil
}

// CreateOrderLink 產生點餐 QR code 的網址。可以重複產生，先前的仍然有效。
func (h *Handler) CreateOrderLink(ctx context.Context, req apigen.CreateOrderLinkRequestObject) (apigen.CreateOrderLinkResponseObject, error) {
	var link string
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		v, err := getVisit(ctx, tx, l.ID, req.Visit)
		if err != nil {
			return err
		}
		if v.LeftAt != nil {
			return errEnded
		}
		tok, hash := token.New(m.BrandID)
		if err := dbgen.New(tx).CreateVisitToken(ctx, dbgen.CreateVisitTokenParams{TokenHash: hash, BrandID: m.BrandID, VisitID: v.ID}); err != nil {
			return fmt.Errorf("建立點餐連結失敗：%w", err)
		}
		u := h.siteURL
		u.Host = m.BrandSlug + "." + u.Host
		link = u.JoinPath("o", tok).String()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreateOrderLink201JSONResponse{Url: link}, nil
}

var errEnded = apierr.Conflict("visit_ended", "the visit has ended")

// EndVisit 是離席：釋出桌位，點餐 QR code 失效。還有沒付的金額時不能離席。
func (h *Handler) EndVisit(ctx context.Context, req apigen.EndVisitRequestObject) (apigen.EndVisitResponseObject, error) {
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		v, err := q.LockVisit(ctx, dbgen.LockVisitParams{ID: req.Visit, LocationID: l.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apierr.NotFound("visit not found")
		}
		if err != nil {
			return fmt.Errorf("鎖定來客失敗：%w", err)
		}
		if v.LeftAt != nil {
			return errEnded
		}
		orders, err := order.OfVisit(ctx, tx, v.ID)
		if err != nil {
			return err
		}
		if order.Total(orders) > 0 {
			return apierr.Conflict("visit_unpaid", "the visit has an unpaid balance")
		}
		now := h.now()
		if err := q.EndVisit(ctx, dbgen.EndVisitParams{ID: v.ID, LeftAt: now}); err != nil {
			return fmt.Errorf("離席失敗：%w", err)
		}
		if err := q.ReleaseVisitTables(ctx, dbgen.ReleaseVisitTablesParams{VisitID: v.ID, LeftAt: now}); err != nil {
			return fmt.Errorf("釋出桌位失敗：%w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.EndVisit204Response{}, nil
}

// LookupVisit 讓顧客用 QR code 查看自己這一桌點了什麼。離席後只回傳已經結束，不再顯示內容。
func (h *Handler) LookupVisit(ctx context.Context, req apigen.LookupVisitRequestObject) (apigen.LookupVisitResponseObject, error) {
	var res apigen.LookupVisit200JSONResponse
	err := access.InVisit(ctx, h.db, req.Body.Token, func(tx pgx.Tx, _ uuid.UUID, v dbgen.GetVisitByTokenRow) error {
		res = apigen.LookupVisit200JSONResponse{
			Brand:    apigen.Location{Slug: v.BrandSlug, Name: v.BrandName},
			Location: apigen.Location{Slug: v.LocationSlug, Name: v.LocationName},
			Ended:    v.LeftAt != nil, Tables: []string{}, Orders: []apigen.Order{},
		}
		if res.Ended {
			return nil
		}
		detail, err := getVisit(ctx, tx, v.LocationID, v.ID)
		if err != nil {
			return err
		}
		res.Tables = detail.TableNames
		if res.Orders, err = order.OfVisit(ctx, tx, v.ID); err != nil {
			return err
		}
		res.Total = order.Total(res.Orders)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (h *Handler) inLocation(ctx context.Context, brand, location string, fn func(tx pgx.Tx, m access.Member, l dbgen.Location) error) error {
	return access.InBrand(ctx, h.db, brand, func(tx pgx.Tx, m access.Member) error {
		l, err := m.Location(ctx, tx, location)
		if err != nil {
			return err
		}
		return fn(tx, m, l)
	})
}
