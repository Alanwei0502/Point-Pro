// Package printer 處理門市的出單機與列印工作。
//
// 出單機自己來問有沒有工作（Star CloudPRNT，見 cloudprnt.go），店裡不用裝程式。
// 其他領域用 Enqueue 在同一個交易裡加入工作，出單機離線不影響點餐與結帳。
package printer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/audit"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/live"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/token"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/ticket"
)

// Handler 處理出單機相關的 API。
type Handler struct {
	db      database.Beginner
	siteURL url.URL
	logger  *slog.Logger
}

// NewHandler 建立 Handler。siteURL 用來組成填進出單機的網址。
func NewHandler(db database.Beginner, siteURL url.URL, logger *slog.Logger) *Handler {
	return &Handler{db: db, siteURL: siteURL, logger: logger}
}

// Enqueue 加入一件列印工作。要和產生它的操作用同一個交易：訂單成立就一定有單子，失敗就不會印。
func Enqueue(ctx context.Context, q *dbgen.Queries, brandID, printerID uuid.UUID, t ticket.Ticket) error {
	return enqueue(ctx, q, brandID, printerID, &t, false)
}

// enqueue 的 t 是 nil 時只開錢櫃，不印東西。
func enqueue(ctx context.Context, q *dbgen.Queries, brandID, printerID uuid.UUID, t *ticket.Ticket, drawer bool) error {
	var raw []byte
	if t != nil {
		var err error
		if raw, err = json.Marshal(t); err != nil {
			return fmt.Errorf("轉換單子失敗：%w", err)
		}
	}
	if err := q.CreatePrintJob(ctx, dbgen.CreatePrintJobParams{BrandID: brandID, PrinterID: printerID, Content: raw, OpensDrawer: drawer}); err != nil {
		return fmt.Errorf("加入列印工作失敗：%w", err)
	}
	return nil
}

// Alerts 是門市每一台出單機目前的狀況，給門市裝置顯示。已經交給別台代印的不用再提醒。
func Alerts(ctx context.Context, q *dbgen.Queries, locationID uuid.UUID) ([]apigen.PrinterAlert, error) {
	rows, err := q.ListPrinters(ctx, locationID)
	if err != nil {
		return nil, fmt.Errorf("查詢出單機失敗：%w", err)
	}
	alerts := []apigen.PrinterAlert{}
	for _, r := range rows {
		if r.SubstituteID == nil {
			alerts = append(alerts, apigen.PrinterAlert{Name: r.Name, Status: status(r)})
		}
	}
	return alerts, nil
}

func status(r dbgen.ListPrintersRow) apigen.PrinterStatus {
	switch {
	case r.Offline: // 離線之前回報的問題已經不準了
		return apigen.PrinterStatusOffline
	case r.Problem != nil:
		return apigen.PrinterStatus(*r.Problem)
	default:
		return apigen.PrinterStatusOk
	}
}

// ListPrinters 列出門市的出單機。
func (h *Handler) ListPrinters(ctx context.Context, req apigen.ListPrintersRequestObject) (apigen.ListPrintersResponseObject, error) {
	res := apigen.ListPrinters200JSONResponse{}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		rows, err := dbgen.New(tx).ListPrinters(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢出單機失敗：%w", err)
		}
		for _, r := range rows {
			res = append(res, apigen.Printer{
				Id: r.ID, Name: r.Name, Status: status(r), LastSeenAt: r.PolledAt, SubstituteId: r.SubstituteID,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// AddPrinter 新增出單機。網址裡有憑證，只在這時回傳一次。
func (h *Handler) AddPrinter(ctx context.Context, req apigen.AddPrinterRequestObject) (apigen.AddPrinterResponseObject, error) {
	var tok string
	name := strings.TrimSpace(req.Body.Name)
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		var hash []byte
		tok, hash = token.New(m.BrandID)
		if err := q.CreatePrinter(ctx, dbgen.CreatePrinterParams{BrandID: m.BrandID, LocationID: l.ID, Name: name, TokenHash: hash}); err != nil {
			return fmt.Errorf("新增出單機失敗：%w", err)
		}
		if err := audit.Record(ctx, tx, m, audit.PrinterAdded, audit.Detail{"name": name, "location": l.Name}); err != nil {
			return err
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	// 憑證放在路徑，不放查詢字串：出單機會自己在後面加上查詢字串。/api 由反向代理轉給這個程式。
	return apigen.AddPrinter201JSONResponse{Url: h.siteURL.JoinPath("api", "printers", tok).String()}, nil
}

// UpdatePrinter 改名，或指定由另一台代印。
func (h *Handler) UpdatePrinter(ctx context.Context, req apigen.UpdatePrinterRequestObject) (apigen.UpdatePrinterResponseObject, error) {
	err := h.inPrinter(ctx, req.Brand, req.Location, req.Printer, func(_ pgx.Tx, q *dbgen.Queries, _ access.Member, _ dbgen.Location, printers []dbgen.LockPrintersRow) error {
		if req.Body.SubstituteId != nil && !canSubstitute(printers, req.Printer, *req.Body.SubstituteId) {
			return apierr.Invalid("printer_substitute_invalid", "the substitute must be another printer that prints for itself")
		}
		err := q.UpdatePrinter(ctx, dbgen.UpdatePrinterParams{
			ID: req.Printer, Name: strings.TrimSpace(req.Body.Name), SubstituteID: req.Body.SubstituteId,
		})
		if err != nil {
			return fmt.Errorf("修改出單機失敗：%w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.UpdatePrinter204Response{}, nil
}

// canSubstitute 確認 by 可以代印 broken 的工作。代印只有一層，才不會一台接一台，最後沒有人印。
func canSubstitute(printers []dbgen.LockPrintersRow, broken, by uuid.UUID) bool {
	found := false
	for _, p := range printers {
		if p.ID == by && p.ID != broken && p.SubstituteID == nil {
			found = true
		}
		if p.SubstituteID != nil && *p.SubstituteID == broken {
			return false
		}
	}
	return found
}

// RemovePrinter 移除出單機，它的網址立刻失效。
func (h *Handler) RemovePrinter(ctx context.Context, req apigen.RemovePrinterRequestObject) (apigen.RemovePrinterResponseObject, error) {
	err := h.inPrinter(ctx, req.Brand, req.Location, req.Printer, func(tx pgx.Tx, q *dbgen.Queries, m access.Member, l dbgen.Location, _ []dbgen.LockPrintersRow) error {
		name, err := q.RevokePrinter(ctx, dbgen.RevokePrinterParams{ID: req.Printer, LocationID: l.ID})
		if err != nil {
			return fmt.Errorf("移除出單機失敗：%w", err)
		}
		if err := q.ReleaseSubstitute(ctx, dbgen.ReleaseSubstituteParams{ID: req.Printer, LocationID: l.ID}); err != nil {
			return fmt.Errorf("取消代印失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.PrinterRemoved, audit.Detail{"name": name, "location": l.Name})
	})
	if err != nil {
		return nil, err
	}
	return apigen.RemovePrinter204Response{}, nil
}

// PrintTestPage 印一張測試頁，用來確認出單機設定好了。
func (h *Handler) PrintTestPage(ctx context.Context, req apigen.PrintTestPageRequestObject) (apigen.PrintTestPageResponseObject, error) {
	err := h.inPrinter(ctx, req.Brand, req.Location, req.Printer, func(_ pgx.Tx, q *dbgen.Queries, m access.Member, l dbgen.Location, _ []dbgen.LockPrintersRow) error {
		return Enqueue(ctx, q, m.BrandID, req.Printer, ticket.Ticket{Lines: []ticket.Line{
			{Text: "測試頁", Size: ticket.Large}, {Text: l.Name}, {Text: "看得到這張單子，代表出單機設定好了。"},
		}})
	})
	if err != nil {
		return nil, err
	}
	return apigen.PrintTestPage204Response{}, nil
}

// inPrinter 鎖住門市的出單機並確認 id 是其中一台，執行 fn 之後通知門市裝置。
func (h *Handler) inPrinter(
	ctx context.Context, brand, location string, id uuid.UUID,
	fn func(tx pgx.Tx, q *dbgen.Queries, m access.Member, l dbgen.Location, printers []dbgen.LockPrintersRow) error,
) error {
	return access.InLocation(ctx, h.db, brand, location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		printers, err := q.LockPrinters(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢出單機失敗：%w", err)
		}
		for _, p := range printers {
			if p.ID != id {
				continue
			}
			if err := fn(tx, q, m, l, printers); err != nil {
				return err
			}
			return live.Publish(ctx, q, l.ID)
		}
		return apierr.NotFound("printer not found")
	})
}
