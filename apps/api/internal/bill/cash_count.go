package bill

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/audit"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
)

// ListCashCounts 列出最近的現金清點，新的在前面。
func (h *Handler) ListCashCounts(ctx context.Context, req apigen.ListCashCountsRequestObject) (apigen.ListCashCountsResponseObject, error) {
	res := apigen.ListCashCounts200JSONResponse{Counts: []apigen.CashCount{}}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		rows, err := dbgen.New(tx).ListCashCounts(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢現金清點失敗：%w", err)
		}
		res.TimeZone, res.Float = l.Timezone, int(l.CashFloat)
		for _, r := range rows {
			expected := int(r.Opening + r.Received)
			res.Counts = append(res.Counts, apigen.CashCount{
				Id: r.ID, Since: r.Since, CountedAt: r.CountedAt, CountedBy: r.CountedBy,
				Opening: int(r.Opening), Received: int(r.Received), Expected: expected,
				Counted: int(r.Counted), Difference: int(r.Counted) - expected, Closing: int(r.Closing),
				Note: r.Note, Replaced: r.ReplacedAt != nil,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// CreateCashCount 清點錢櫃的現金，算出這段時間應有的金額。
func (h *Handler) CreateCashCount(ctx context.Context, req apigen.CreateCashCountRequestObject) (apigen.CreateCashCountResponseObject, error) {
	var id uuid.UUID
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		// 和結帳、作廢用同一個鎖：每一筆現金都剛好落在一次清點裡。
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		since, opening, err := h.countFrom(ctx, q, l, *req.Body)
		if err != nil {
			return err
		}
		received, err := q.SumCashSince(ctx, dbgen.SumCashSinceParams{LocationID: l.ID, Since: since})
		if err != nil {
			return fmt.Errorf("統計現金失敗：%w", err)
		}
		counted := int32(req.Body.Counted)
		id, err = q.CreateCashCount(ctx, dbgen.CreateCashCountParams{
			BrandID: m.BrandID, LocationID: l.ID, Since: since, Opening: opening, Received: int32(received),
			Counted: counted, Closing: min(counted, l.CashFloat), CountedBy: m.DisplayName,
		})
		if err != nil {
			return fmt.Errorf("儲存現金清點失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.CashCounted, audit.Detail{
			"location": l.Name, "counted": strconv.Itoa(int(counted)), "difference": strconv.Itoa(int(counted) - int(opening) - int(received)),
		})
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreateCashCount201JSONResponse{Id: id}, nil
}

// countFrom 決定這次清點從什麼時候、從多少錢開始算。要先鎖住門市。
func (h *Handler) countFrom(ctx context.Context, q *dbgen.Queries, l dbgen.Location, in apigen.CashCountInput) (since time.Time, opening int32, err error) {
	replace := in.Replace != nil && *in.Replace
	last, err := q.GetLastCashCount(ctx, l.ID)
	found := !errors.Is(err, pgx.ErrNoRows)
	if err != nil && found {
		return since, 0, fmt.Errorf("查詢上次的現金清點失敗：%w", err)
	}
	// 店員看到的不是最近一次：別人剛清點過，或這次其實已經存好了，只是沒收到回應。
	if found != (in.PreviousId != nil) || found && *in.PreviousId != last.ID || replace && !found {
		return since, 0, apierr.Conflict("count_outdated", "the cash was counted by someone else")
	}
	switch {
	case replace:
		if err := q.ReplaceCashCount(ctx, last.ID); err != nil {
			return since, 0, fmt.Errorf("取代上次的現金清點失敗：%w", err)
		}
		return last.Since, last.Opening, nil
	case found:
		return last.CountedAt, last.Closing, nil
	}
	zone, err := time.LoadLocation(l.Timezone)
	if err != nil {
		return since, 0, fmt.Errorf("門市 %s 的時區不正確：%w", l.ID, err)
	}
	y, m, d := h.now().In(zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, zone), l.CashFloat, nil
}

// SetCashCountNote 替清點寫備註，通常是差額的原因。
func (h *Handler) SetCashCountNote(ctx context.Context, req apigen.SetCashCountNoteRequestObject) (apigen.SetCashCountNoteResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		n, err := dbgen.New(tx).SetCashCountNote(ctx, dbgen.SetCashCountNoteParams{ID: req.Count, LocationID: l.ID, Note: req.Body.Note})
		if err != nil {
			return fmt.Errorf("儲存備註失敗：%w", err)
		}
		if n == 0 {
			return apierr.NotFound("cash count not found")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetCashCountNote204Response{}, nil
}

// SetCashFloat 設定零用金。上次清點已經留在錢櫃的錢不變，下一次清點完才照新的金額留。
func (h *Handler) SetCashFloat(ctx context.Context, req apigen.SetCashFloatRequestObject) (apigen.SetCashFloatResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		err := dbgen.New(tx).SetCashFloat(ctx, dbgen.SetCashFloatParams{ID: l.ID, Amount: int32(req.Body.Amount)})
		if err != nil {
			return fmt.Errorf("儲存零用金失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.CashFloatSet, audit.Detail{"location": l.Name, "amount": strconv.Itoa(req.Body.Amount)})
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetCashFloat204Response{}, nil
}
