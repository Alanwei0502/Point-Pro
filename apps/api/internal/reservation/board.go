package reservation

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
)

// maxSearchResults 要和 openapi.yaml 的說明一致。
const maxSearchResults = 20

// ListReservations 回傳某一天的訂位、座位圖與桌位佔用；沒有指定日期就是門市當地的今天。
func (h *Handler) ListReservations(ctx context.Context, req apigen.ListReservationsRequestObject) (apigen.ListReservationsResponseObject, error) {
	var res apigen.ListReservations200JSONResponse
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		r, err := loadRules(ctx, tx, l)
		if err != nil {
			return err
		}
		now := h.now()
		date := dayOf(now.In(r.zone))
		if req.Params.Date != nil {
			date = dayOf(req.Params.Date.Time)
		}
		from, until := date.at(0, r.zone), date.addDays(1).at(0, r.zone)
		rows, err := q.ListReservations(ctx, dbgen.ListReservationsParams{LocationID: l.ID, FromTime: from, UntilTime: &until})
		if err != nil {
			return fmt.Errorf("查詢訂位失敗：%w", err)
		}
		f, err := loadFloor(ctx, tx, l.ID, from, until, now, r.dining)
		if err != nil {
			return err
		}
		plan, err := LoadFloorPlan(ctx, q, l)
		if err != nil {
			return err
		}
		week, err := loadWeek(ctx, q, l, r, date)
		if err != nil {
			return err
		}
		res = apigen.ListReservations200JSONResponse{
			Date: toDate(date), TimeZone: l.Timezone, Now: now, BookableFrom: r.staffBookableFrom(now), DiningMinutes: int(l.DiningMinutes),
			Slots: append([]time.Time{}, r.slotsOn(date)...), Plan: plan, Tables: toTables(f.rows), Holds: toHolds(f.holds),
			Reservations: toReservations(rows), Week: week,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SearchReservations 用姓名或電話找今天之後還在等待的訂位：顧客打電話來改時間時，通常說不清楚訂哪一天。
func (h *Handler) SearchReservations(ctx context.Context, req apigen.SearchReservationsRequestObject) (apigen.SearchReservationsResponseObject, error) {
	var res apigen.SearchReservations200JSONResponse
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		zone, err := time.LoadLocation(l.Timezone)
		if err != nil {
			return fmt.Errorf("門市的時區不正確：%w", err)
		}
		search, limit := strings.TrimSpace(req.Body.Query), int32(maxSearchResults)
		rows, err := dbgen.New(tx).ListReservations(ctx, dbgen.ListReservationsParams{
			LocationID: l.ID, FromTime: dayOf(h.now().In(zone)).at(0, zone), Search: search, Digits: phoneDigits(search), MaxRows: &limit,
		})
		if err != nil {
			return fmt.Errorf("搜尋訂位失敗：%w", err)
		}
		res = toReservations(rows)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// phoneDigits 取出電話的數字；內容不像電話時回傳空字串，「王 3」才不會找到所有電話裡有 3 的人。
func phoneDigits(s string) string {
	var digits strings.Builder
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			digits.WriteRune(c)
		case !strings.ContainsRune("+-() ", c):
			return ""
		}
	}
	return digits.String()
}

func loadWeek(ctx context.Context, q *dbgen.Queries, l dbgen.Location, r rules, date day) ([]apigen.ReservationWeekday, error) {
	monday := weekOf(date)
	rows, err := q.CountReservationsByDay(ctx, dbgen.CountReservationsByDayParams{
		Timezone: l.Timezone, LocationID: l.ID, FromTime: monday.at(0, r.zone), UntilTime: monday.addDays(7).at(0, r.zone),
	})
	if err != nil {
		return nil, fmt.Errorf("查詢一週的訂位失敗：%w", err)
	}
	counts := map[string]dbgen.CountReservationsByDayRow{}
	for _, x := range rows {
		counts[x.Date] = x
	}
	week := make([]apigen.ReservationWeekday, 0, 7)
	for n := range 7 {
		d := toDate(monday.addDays(n))
		c := counts[d.String()]
		week = append(week, apigen.ReservationWeekday{
			Date: d, Open: len(r.slotsOn(monday.addDays(n))) > 0, Reservations: int(c.Reservations), People: int(c.People),
		})
	}
	return week, nil
}

func toReservations(rows []dbgen.ListReservationsRow) []apigen.Reservation {
	list := make([]apigen.Reservation, 0, len(rows))
	for _, x := range rows {
		list = append(list, apigen.Reservation{
			Id: x.ID, Status: apigen.ReservationStatus(x.Status), StartsAt: x.StartsAt, EndsAt: x.EndsAt,
			PartySize: int(x.PartySize), Name: x.GuestName, Phone: x.GuestPhone, Email: x.GuestEmail, Note: x.Note, Tables: x.TableNames,
			PastVisits: int(x.PastVisits), PastNoShows: int(x.PastNoShows),
		})
	}
	return list
}

func toHolds(rows []dbgen.ListHoldsRow) []apigen.TableHold {
	holds := make([]apigen.TableHold, 0, len(rows))
	for _, x := range rows {
		var reservation *uuid.UUID
		if reservation = x.ReservationID; reservation == nil {
			reservation = x.VisitReservationID // 由訂位入座的來客
		}
		holds = append(holds, apigen.TableHold{
			TableId: x.TableID, StartsAt: x.StartsAt, EndsAt: x.EndsAt, PartySize: int(x.PartySize),
			ReservationId: reservation, VisitId: x.VisitID,
		})
	}
	return holds
}
