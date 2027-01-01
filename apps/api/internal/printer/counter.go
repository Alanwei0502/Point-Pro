package printer

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/live"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/ticket"
)

// Counter 是印結帳明細的出單機，錢櫃也接在這一台。
type Counter struct {
	id uuid.UUID
	// Offline 是實際會印的那一台沒有連線，這時開不了錢櫃。
	Offline bool
}

// CounterOf 查出門市印結帳明細的出單機。沒有設定，或那一台已經移除時是 nil。
func CounterOf(ctx context.Context, q *dbgen.Queries, locationID uuid.UUID) (*Counter, error) {
	r, err := q.GetReceiptPrinter(ctx, locationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查詢印結帳明細的出單機失敗：%w", err)
	}
	return &Counter{id: r.ID, Offline: r.Offline}, nil
}

// Send 加入一件工作：receipt 是要印的明細（nil 是不印），drawer 是要不要打開錢櫃。
// 單子可能重複、不會遺漏；錢櫃相反，最多打開一次，超過 1 分鐘就不開了。
func (c Counter) Send(ctx context.Context, q *dbgen.Queries, brandID uuid.UUID, receipt *ticket.Ticket, drawer bool) error {
	return enqueue(ctx, q, brandID, c.id, receipt, drawer)
}

// GetCounterPrinting 回傳櫃台的列印設定。
func (h *Handler) GetCounterPrinting(ctx context.Context, req apigen.GetCounterPrintingRequestObject) (apigen.GetCounterPrintingResponseObject, error) {
	var res apigen.GetCounterPrinting200JSONResponse
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		c, err := CounterOf(ctx, dbgen.New(tx), l.ID)
		if c != nil {
			res.ReceiptPrinterId = &c.id
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SetCounterPrinting 設定結帳明細由哪一台印，錢櫃也接在這一台。
func (h *Handler) SetCounterPrinting(ctx context.Context, req apigen.SetCounterPrintingRequestObject) (apigen.SetCounterPrintingResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		printers, err := q.LockPrinters(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢出單機失敗：%w", err)
		}
		id := req.Body.ReceiptPrinterId
		if id != nil && !slices.ContainsFunc(printers, func(p dbgen.LockPrintersRow) bool { return p.ID == *id }) {
			return apierr.Invalid("printer_not_found", "the printer does not exist in this location")
		}
		if err := q.SetReceiptPrinter(ctx, dbgen.SetReceiptPrinterParams{ID: l.ID, PrinterID: id}); err != nil {
			return fmt.Errorf("儲存櫃台的列印設定失敗：%w", err)
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetCounterPrinting204Response{}, nil
}
