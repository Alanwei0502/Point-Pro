// Package visit 處理來客：入座、點餐 QR code 與離席。
package visit

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/audit"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/device"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/menu"
	"github.com/Alanwei0502/takotable/apps/api/internal/order"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/token"
	"github.com/Alanwei0502/takotable/apps/api/internal/printer"
	"github.com/Alanwei0502/takotable/apps/api/internal/reservation"
	"github.com/Alanwei0502/takotable/apps/api/internal/ticket"
	"github.com/Alanwei0502/takotable/apps/api/internal/waitlist"
)

// Handler 處理來客的 API。
type Handler struct {
	db      database.Beginner
	images  menu.Images
	siteURL url.URL
	now     func() time.Time
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner, images menu.Images, siteURL url.URL) *Handler {
	return &Handler{db: db, images: images, siteURL: siteURL, now: time.Now}
}

// GetFloor 回傳門市目前的桌位與用餐中的來客。
func (h *Handler) GetFloor(ctx context.Context, req apigen.GetFloorRequestObject) (apigen.GetFloorResponseObject, error) {
	var res apigen.GetFloor200JSONResponse
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		tables, err := FloorTables(ctx, q, l, h.now())
		if err != nil {
			return err
		}
		visits, err := q.ListActiveVisits(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢來客失敗：%w", err)
		}
		waiting, err := q.ListWaitingCalls(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢呼叫店員失敗：%w", err)
		}
		calls := map[uuid.UUID][]apigen.StaffCall{}
		for _, c := range waiting {
			calls[c.VisitID] = append(calls[c.VisitID], apigen.StaffCall{Kind: apigen.StaffCallKind(c.Kind), CalledAt: c.CalledAt})
		}
		plan, err := reservation.LoadFloorPlan(ctx, q, l)
		if err != nil {
			return err
		}
		res = apigen.GetFloor200JSONResponse{
			TimeZone: l.Timezone, Plan: plan, Tables: tables, Visits: make([]apigen.VisitSummary, 0, len(visits)),
		}
		for _, v := range visits {
			res.Visits = append(res.Visits, apigen.VisitSummary{
				Id: v.ID, PartySize: int(v.PartySize), SeatedAt: v.SeatedAt, GuestName: v.GuestName,
				PendingQuantity: int(v.Pending), Paid: v.Paid, PartlyPaid: v.Charged && !v.Paid, Calls: append([]apigen.StaffCall{}, calls[v.ID]...),
				Total: order.Charge(int(v.Subtotal), order.Discount{Name: v.DiscountName, Percent: v.DiscountPercent, Amount: v.DiscountAmount}, int(v.ServiceChargePercent)).Total,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// FloorTables 列出門市的桌位、現在坐著誰，以及接下來的訂位時間。
func FloorTables(ctx context.Context, q *dbgen.Queries, l dbgen.Location, now time.Time) ([]apigen.FloorTable, error) {
	rows, err := q.ListTables(ctx, l.ID)
	if err != nil {
		return nil, fmt.Errorf("查詢桌位失敗：%w", err)
	}
	s, err := loadSeating(ctx, q, l.ID, now)
	if err != nil {
		return nil, err
	}
	shownBefore, err := reservationsShownBefore(l, now)
	if err != nil {
		return nil, err
	}
	tables := make([]apigen.FloorTable, 0, len(rows))
	for _, t := range rows {
		table := apigen.FloorTable{Id: t.ID, Name: t.Name, Capacity: int(t.Capacity), Placement: reservation.Placement(t)}
		if id, ok := s.occupied[t.ID]; ok {
			table.VisitId = &id
		}
		if at, ok := s.next[t.ID]; ok && at.Before(shownBefore) {
			table.NextReservationAt = &at
		}
		tables = append(tables, table)
	}
	return tables, nil
}

// reservationsShownBefore 是座位圖只寫到什麼時候以前開始的訂位。畫面上只有時間、沒有日期，所以只寫門市當地今天的。
//
// 快到午夜時，還要寫出現在帶位會碰到的訂位：午夜後也營業的門市，現場客只能坐到那時候（見 freeUntil）。
func reservationsShownBefore(l dbgen.Location, now time.Time) (time.Time, error) {
	zone, err := time.LoadLocation(l.Timezone)
	if err != nil {
		return time.Time{}, fmt.Errorf("門市的時區不正確：%w", err)
	}
	y, m, d := now.In(zone).Date()
	midnight := time.Date(y, m, d+1, 0, 0, 0, 0, zone)
	if end := expectedEnd(l, now); end.After(midnight) {
		return end, nil
	}
	return midnight, nil
}

// seating 是桌位目前的狀態：誰坐著，以及現在或接下來的訂位，不限今天。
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

// SeatVisit 讓客人入座，可以是剛到的現場客、候位中或已經訂位的客人。
func (h *Handler) SeatVisit(ctx context.Context, req apigen.SeatVisitRequestObject) (apigen.SeatVisitResponseObject, error) {
	var id uuid.UUID
	b := req.Body
	if b.ReservationId != nil && b.WaitlistId != nil {
		return nil, apierr.Invalid("invalid_request", "a party is either reserved or waiting, not both")
	}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) (err error) {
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
		if b.WaitlistId != nil {
			// 後面的步驟失敗時一起復原，這一組仍然在候位。
			if err := waitlist.Close(ctx, q, l.ID, *b.WaitlistId, now); err != nil {
				return err
			}
		}
		periods, err := freeUntil(ctx, q, l.ID, b.TableIds, now, expectedEnd(l, now))
		if err != nil {
			return err
		}
		id, err = q.CreateVisit(ctx, dbgen.CreateVisitParams{
			BrandID: m.BrandID, LocationID: l.ID, ReservationID: b.ReservationId, PartySize: int32(b.PartySize), SeatedAt: now,
			ServiceChargePercent: l.ServiceChargePercent,
		})
		if err != nil {
			return fmt.Errorf("建立來客失敗：%w", err)
		}
		if b.WaitlistId != nil {
			if err := q.SetWaitlistVisit(ctx, dbgen.SetWaitlistVisitParams{ID: *b.WaitlistId, VisitID: id}); err != nil {
				return fmt.Errorf("記錄候位的來客失敗：%w", err)
			}
		}
		if err := hold(ctx, q, l, id, now, periods); err != nil {
			return err
		}
		// 同一個交易：桌子被別人先坐走時，不會印出沒有用的 QR code。
		p, err := printer.QRPrinterOf(ctx, q, l.ID)
		if err != nil {
			return err
		}
		if p != nil && p.OnSeating {
			if err := h.printOrderLink(ctx, tx, m, l, *p, id); err != nil {
				return err
			}
		}
		return live.Publish(ctx, q, l.ID)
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

// expectedEnd 是客人預計用餐到什麼時候。
func expectedEnd(l dbgen.Location, seatedAt time.Time) time.Time {
	return seatedAt.Add(time.Duration(l.DiningMinutes) * time.Minute)
}

// freeUntil 確認桌子現在都可以坐，並決定各自佔用到什麼時候：
// 預計離開的時間，但不會蓋過同一張桌子接下來的訂位。
func freeUntil(ctx context.Context, q *dbgen.Queries, locationID uuid.UUID, ids []uuid.UUID, now, end time.Time) (map[uuid.UUID]time.Time, error) {
	tables, err := q.ListTables(ctx, locationID)
	if err != nil {
		return nil, fmt.Errorf("查詢桌位失敗：%w", err)
	}
	known := map[uuid.UUID]bool{}
	for _, t := range tables {
		known[t.ID] = true
	}
	s, err := loadSeating(ctx, q, locationID, now)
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
		until[id] = end
		if next, ok := s.next[id]; ok && next.Before(end) {
			if !next.After(now) {
				return nil, apierr.Conflict("table_reserved", "table is held for a reservation")
			}
			until[id] = next
		}
	}
	return until, nil
}

// hold 讓來客從現在開始佔用桌子，到各自的時間為止。
func hold(ctx context.Context, q *dbgen.Queries, l dbgen.Location, visit uuid.UUID, now time.Time, until map[uuid.UUID]time.Time) error {
	for table, end := range until {
		if err := q.HoldTableForVisit(ctx, dbgen.HoldTableForVisitParams{
			BrandID: l.BrandID, LocationID: l.ID, TableID: table, VisitID: visit, StartsAt: now, EndsAt: end,
		}); err != nil {
			return fmt.Errorf("佔用桌位失敗：%w", err)
		}
	}
	return nil
}

// MoveVisit 是換桌：指定的桌子就是換好之後全部的桌子，原本就在用的不受影響。
func (h *Handler) MoveVisit(ctx context.Context, req apigen.MoveVisitRequestObject) (apigen.MoveVisitResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		v, err := lockSeated(ctx, q, l.ID, req.Visit)
		if err != nil {
			return err
		}
		current, err := q.ListVisitTables(ctx, v.ID)
		if err != nil {
			return fmt.Errorf("查詢來客的桌位失敗：%w", err)
		}
		added := slices.DeleteFunc(slices.Clone(req.Body.TableIds), func(id uuid.UUID) bool { return slices.Contains(current, id) })
		now := h.now()
		// 換桌不重新計算用餐時間。已經坐超時的，新的桌子也立刻算超時，和原本的桌子一樣處理。
		end := expectedEnd(l, v.SeatedAt)
		if !end.After(now) {
			end = now.Add(time.Microsecond) // 資料庫的時間精確到微秒，佔用時間不能是空的
		}
		until, err := freeUntil(ctx, q, l.ID, added, now, end)
		if err != nil {
			return err
		}
		if err := q.ReleaseMovedTables(ctx, dbgen.ReleaseMovedTablesParams{VisitID: v.ID, Kept: req.Body.TableIds}); err != nil {
			return fmt.Errorf("釋出桌位失敗：%w", err)
		}
		if err := hold(ctx, q, l, v.ID, now, until); err != nil {
			return err
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.MoveVisit204Response{}, nil
}

// GetVisit 回傳來客與所有訂單。
func (h *Handler) GetVisit(ctx context.Context, req apigen.GetVisitRequestObject) (apigen.GetVisitResponseObject, error) {
	var res apigen.GetVisit200JSONResponse
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		v, err := getVisit(ctx, tx, l.ID, req.Visit)
		if err != nil {
			return err
		}
		orders, err := order.OfVisit(ctx, tx, v.ID)
		if err != nil {
			return err
		}
		calls, err := callsOf(ctx, tx, v.ID)
		if err != nil {
			return err
		}
		shares, err := order.SharesOf(ctx, dbgen.New(tx), v.ID)
		if err != nil {
			return err
		}
		c := order.Charge(order.Subtotal(orders), order.Discount{Name: v.DiscountName, Percent: v.DiscountPercent, Amount: v.DiscountAmount}, int(v.ServiceChargePercent))
		res = apigen.GetVisit200JSONResponse{
			Id: v.ID, TimeZone: l.Timezone, PartySize: int(v.PartySize), SeatedAt: v.SeatedAt, LeftAt: v.LeftAt, GuestName: v.GuestName,
			Tables: v.TableNames, Orders: orders, Paid: v.Paid,
			Charges:     c,
			Calls:       calls,
			Shares:      shares,
			CanCheckout: !v.Paid && c.Subtotal > 0 && (v.LeftAt == nil || v.Voided),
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
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) (err error) {
		link, _, err = h.orderLink(ctx, tx, m, l.ID, req.Visit)
		return err
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreateOrderLink201JSONResponse{Url: link}, nil
}

// PrintOrderLink 印一張點餐 QR code。每一張的網址都不同，先前的仍然有效。
func (h *Handler) PrintOrderLink(ctx context.Context, req apigen.PrintOrderLinkRequestObject) (apigen.PrintOrderLinkResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		p, err := printer.QRPrinterOf(ctx, dbgen.New(tx), l.ID)
		if err != nil {
			return err
		}
		if p == nil {
			return apierr.Invalid("qr_printer_missing", "no printer is set up for the ordering QR code")
		}
		return h.printOrderLink(ctx, tx, m, l, *p, req.Visit)
	})
	if err != nil {
		return nil, err
	}
	return apigen.PrintOrderLink204Response{}, nil
}

func (h *Handler) printOrderLink(ctx context.Context, tx pgx.Tx, m access.Member, l dbgen.Location, p printer.QRPrinter, visitID uuid.UUID) error {
	link, v, err := h.orderLink(ctx, tx, m, l.ID, visitID)
	if err != nil {
		return err
	}
	return p.Send(ctx, dbgen.New(tx), m.BrandID, v.ID, ticket.Ticket{Lines: []ticket.Line{
		{Text: m.BrandName, Size: ticket.Large}, {Text: l.Name}, {Rule: true},
		{Text: "桌位 " + strings.Join(v.TableNames, "、"), Size: ticket.Large}, {QR: link},
		{Text: "用手機掃描點餐，同桌都可以掃"}, {Text: "離席後失效"},
	}})
}

// orderLink 產生一個新的點餐網址。已經離席的來客不行。
func (h *Handler) orderLink(ctx context.Context, tx pgx.Tx, m access.Member, locationID, visitID uuid.UUID) (string, dbgen.GetVisitRow, error) {
	v, err := getVisit(ctx, tx, locationID, visitID)
	if err != nil {
		return "", v, err
	}
	if v.LeftAt != nil {
		return "", v, errEnded
	}
	tok, hash := token.New(m.BrandID)
	if err := dbgen.New(tx).CreateVisitToken(ctx, dbgen.CreateVisitTokenParams{TokenHash: hash, BrandID: m.BrandID, VisitID: v.ID}); err != nil {
		return "", v, fmt.Errorf("建立點餐連結失敗：%w", err)
	}
	u := h.siteURL
	u.Host = m.BrandSlug + "." + u.Host
	return u.JoinPath("o", tok).String(), v, nil
}

var errEnded = apierr.Conflict("visit_ended", "the visit has ended")

// lockSeated 鎖住還在用餐的來客。同時鎖門市，桌位的分配才會排隊。
func lockSeated(ctx context.Context, q *dbgen.Queries, locationID, id uuid.UUID) (dbgen.LockVisitRow, error) {
	if err := q.LockLocation(ctx, locationID); err != nil {
		return dbgen.LockVisitRow{}, fmt.Errorf("鎖定門市失敗：%w", err)
	}
	v, err := q.LockVisit(ctx, dbgen.LockVisitParams{ID: id, LocationID: locationID})
	if errors.Is(err, pgx.ErrNoRows) {
		return v, apierr.NotFound("visit not found")
	}
	if err != nil {
		return v, fmt.Errorf("鎖定來客失敗：%w", err)
	}
	if v.LeftAt != nil {
		return v, errEnded
	}
	return v, nil
}

// EndVisit 是離席：釋出桌位，點餐 QR code 失效。還沒結帳時不能離席。
func (h *Handler) EndVisit(ctx context.Context, req apigen.EndVisitRequestObject) (apigen.EndVisitResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		unpaid, err := h.end(ctx, tx, l.ID, req.Visit)
		if err != nil {
			return err
		}
		if unpaid.due {
			return apierr.Conflict("visit_unpaid", "the visit has an unpaid balance") // 交易會復原
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.EndVisit204Response{}, nil
}

// LeaveUnpaid 是未付款離開：需要主管授權，並留下操作紀錄。
func (h *Handler) LeaveUnpaid(ctx context.Context, req apigen.LeaveUnpaidRequestObject) (apigen.LeaveUnpaidResponseObject, error) {
	var denied error
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		var approver string
		var err error
		approver, denied, err = device.Approve(ctx, tx, l.ID, *req.Body)
		if err != nil || denied != nil {
			return err
		}
		v, err := getVisit(ctx, tx, l.ID, req.Visit)
		if err != nil {
			return err
		}
		unpaid, err := h.end(ctx, tx, l.ID, v.ID)
		if err != nil || !unpaid.due {
			return err
		}
		return audit.Record(ctx, tx, m, audit.VisitLeftUnpaid, audit.Detail{
			"total": strconv.Itoa(unpaid.total), "subject": strings.Join(v.TableNames, "、"), "approver": approver, "location": l.Name,
		})
	})
	if err := errors.Join(err, denied); err != nil {
		return nil, err
	}
	return apigen.LeaveUnpaid204Response{}, nil
}

// balance 是還沒付的金額。折到 0 元的也要結帳，所以不能只看金額。
type balance struct {
	due   bool
	total int
}

// balanceOf 算出來客還沒付的金額。拆帳時只算還沒付的那幾份。
func balanceOf(ctx context.Context, tx pgx.Tx, v dbgen.LockVisitRow) (b balance, err error) {
	q := dbgen.New(tx)
	s, err := order.StateOf(ctx, q, &v.ID, nil)
	if err != nil || s.Paid {
		return b, err
	}
	if s.PartlyPaid {
		shares, err := order.SharesOf(ctx, q, v.ID)
		for _, s := range shares {
			if !s.Paid {
				b.due = true
				b.total += s.Total
			}
		}
		return b, err
	}
	orders, err := order.OfVisit(ctx, tx, v.ID)
	c := order.Charge(order.Subtotal(orders), order.Discount{Name: v.DiscountName, Percent: v.DiscountPercent, Amount: v.DiscountAmount}, int(v.ServiceChargePercent))
	return balance{due: c.Subtotal > 0, total: c.Total}, err
}

// end 結束來客並釋出桌位，回傳還沒付的金額，由呼叫的人決定能不能接受。
func (h *Handler) end(ctx context.Context, tx pgx.Tx, locationID, id uuid.UUID) (unpaid balance, err error) {
	q := dbgen.New(tx)
	v, err := lockSeated(ctx, q, locationID, id)
	if err != nil {
		return unpaid, err
	}
	if unpaid, err = balanceOf(ctx, tx, v); err != nil {
		return unpaid, err
	}
	return unpaid, leave(ctx, q, locationID, id, h.now())
}

// leave 記下離席的時間並釋出桌位。要先確認可以離席。
func leave(ctx context.Context, q *dbgen.Queries, locationID, id uuid.UUID, at time.Time) error {
	if err := q.EndVisit(ctx, dbgen.EndVisitParams{ID: id, LeftAt: at}); err != nil {
		return fmt.Errorf("離席失敗：%w", err)
	}
	if err := q.AnswerAllCalls(ctx, id); err != nil {
		return fmt.Errorf("結束呼叫店員失敗：%w", err)
	}
	if err := q.ReleaseVisitTables(ctx, dbgen.ReleaseVisitTablesParams{VisitID: id, LeftAt: at}); err != nil {
		return fmt.Errorf("釋出桌位失敗：%w", err)
	}
	return live.Publish(ctx, q, locationID)
}

// LookupVisit 讓顧客用 QR code 查看自己這一桌點了什麼。離席後只回傳已經結束，不再顯示內容。
func (h *Handler) LookupVisit(ctx context.Context, req apigen.LookupVisitRequestObject) (apigen.LookupVisitResponseObject, error) {
	var res apigen.LookupVisit200JSONResponse
	err := access.InVisit(ctx, h.db, req.Body.Token, func(tx pgx.Tx, _ uuid.UUID, v dbgen.GetVisitByTokenRow) (err error) {
		res = apigen.LookupVisit200JSONResponse{
			Brand:    apigen.Location{Slug: v.BrandSlug, Name: v.BrandName},
			Location: apigen.Location{Slug: v.LocationSlug, Name: v.LocationName},
			Ended:    v.LeftAt != nil, Tables: []string{}, Orders: []apigen.Order{}, Calls: []apigen.StaffCallKind{},
		}
		if res.Ended {
			res.Version, err = version(res)
			return err
		}
		detail, err := getVisit(ctx, tx, v.LocationID, v.ID)
		if err != nil {
			return err
		}
		res.Tables, res.Paid, res.CallsEnabled = detail.TableNames, detail.Paid, v.StaffCallsEnabled
		shares, err := order.SharesOf(ctx, dbgen.New(tx), v.ID)
		if err != nil {
			return err
		}
		res.Split, res.PartlyPaid = len(shares) > 0, detail.Charged && !detail.Paid
		calls, err := callsOf(ctx, tx, v.ID)
		if err != nil {
			return err
		}
		for _, c := range calls {
			res.Calls = append(res.Calls, c.Kind)
		}
		if res.OrderingPause, err = order.PauseOf(ctx, dbgen.New(tx), v.LocationID); err != nil {
			return err
		}
		if res.Orders, err = order.OfVisit(ctx, tx, v.ID); err != nil {
			return err
		}
		res.Charges = order.Charge(order.Subtotal(res.Orders), order.Discount{Name: detail.DiscountName, Percent: detail.DiscountPercent, Amount: detail.DiscountAmount}, int(detail.ServiceChargePercent))
		_, err = dbgen.New(tx).GetLinePayAccount(ctx, v.LocationID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("查詢 LINE Pay 設定失敗：%w", err)
		}
		res.LinePay = err == nil
		shop, err := menu.OfLocation(ctx, tx, h.images, v.LocationID)
		if err != nil {
			return err
		}
		res.Version, err = version(res, shop)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// version 由內容算出，內容相同就相同。不用「每次修改就加一」的版本號：
// 點餐、上菜、改價、換桌、結帳⋯⋯只要有一個地方忘了加，顧客就看不到變動。
func version(contents ...any) (string, error) {
	b, err := json.Marshal(contents)
	if err != nil {
		return "", fmt.Errorf("計算頁面的版本失敗：%w", err)
	}
	sum := sha256.Sum256(b)
	return base64.RawURLEncoding.EncodeToString(sum[:12]), nil
}
