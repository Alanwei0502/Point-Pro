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
	return enqueue(ctx, q, dbgen.CreatePrintJobParams{BrandID: brandID, PrinterID: c.id, OpensDrawer: drawer}, receipt)
}

// QRPrinter 是印點餐 QR code 的出單機。
type QRPrinter struct {
	id uuid.UUID
	// OnSeating 是入座時自動印。
	OnSeating bool
}

// QRPrinterOf 查出門市印點餐 QR code 的出單機。沒有設定，或那一台已經移除時是 nil。
func QRPrinterOf(ctx context.Context, q *dbgen.Queries, locationID uuid.UUID) (*QRPrinter, error) {
	r, err := q.GetQRPrinter(ctx, locationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查詢印點餐 QR code 的出單機失敗：%w", err)
	}
	return &QRPrinter{id: r.ID, OnSeating: r.PrintsQrOnSeating}, nil
}

// Send 加入一張來客的點餐 QR code。還沒印客人就離席的話不會再印。
func (p QRPrinter) Send(ctx context.Context, q *dbgen.Queries, brandID, visitID uuid.UUID, t ticket.Ticket) error {
	return enqueue(ctx, q, dbgen.CreatePrintJobParams{BrandID: brandID, PrinterID: p.id, VisitID: &visitID}, &t)
}

// GetCounterPrinting 回傳櫃台的列印設定。
func (h *Handler) GetCounterPrinting(ctx context.Context, req apigen.GetCounterPrintingRequestObject) (apigen.GetCounterPrintingResponseObject, error) {
	var res apigen.GetCounterPrinting200JSONResponse
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		c, err := CounterOf(ctx, q, l.ID)
		if err != nil {
			return err
		}
		if c != nil {
			res.ReceiptPrinterId = &c.id
		}
		qr, err := QRPrinterOf(ctx, q, l.ID)
		if qr != nil {
			res.QrPrinterId, res.PrintQrOnSeating = &qr.id, qr.OnSeating
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SetCounterPrinting 設定結帳明細（與錢櫃）和點餐 QR code 各由哪一台印。
func (h *Handler) SetCounterPrinting(ctx context.Context, req apigen.SetCounterPrintingRequestObject) (apigen.SetCounterPrintingResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		printers, err := q.LockPrinters(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢出單機失敗：%w", err)
		}
		b := req.Body
		for _, id := range []*uuid.UUID{b.ReceiptPrinterId, b.QrPrinterId} {
			if id != nil && !slices.ContainsFunc(printers, func(p dbgen.LockPrintersRow) bool { return p.ID == *id }) {
				return apierr.Invalid("printer_not_found", "the printer does not exist in this location")
			}
		}
		if b.PrintQrOnSeating && b.QrPrinterId == nil {
			return apierr.Invalid("qr_printer_missing", "choose a printer for the ordering QR code")
		}
		if err := q.SetCounterPrinting(ctx, dbgen.SetCounterPrintingParams{
			ID: l.ID, ReceiptPrinterID: b.ReceiptPrinterId, QrPrinterID: b.QrPrinterId, PrintsQrOnSeating: b.PrintQrOnSeating,
		}); err != nil {
			return fmt.Errorf("儲存櫃台的列印設定失敗：%w", err)
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetCounterPrinting204Response{}, nil
}
