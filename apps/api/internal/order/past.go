package order

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
)

// Past 是斷網時在店裡點的訂單，恢復後才補上來。VisitID 與 CustomerName 剛好有一個。
type Past struct {
	BrandID, LocationID uuid.UUID
	ID                  uuid.UUID
	VisitID             *uuid.UUID
	CustomerName        *string
	PlacedBy            string
	At                  time.Time
	Lines               []apigen.OfflineLine
}

// RecordPast 照點餐當時的內容與價格成立訂單，不重新檢查菜單：餐點已經做了，可能也收了錢。
// 一律算已上菜，也不印廚房單，廚房才不會再做一次。要先鎖住門市。
func RecordPast(ctx context.Context, tx pgx.Tx, p Past) error {
	lines := make([]line, 0, len(p.Lines))
	for _, in := range p.Lines {
		l := line{id: &in.Id, ItemID: in.ItemId, Name: in.Name, Options: in.Options, UnitPrice: in.UnitPrice, Quantity: in.Quantity, Note: in.Note}
		for _, part := range in.Parts {
			l.Parts = append(l.Parts, line{ItemID: part.ItemId, Name: part.Name, Options: part.Options, Quantity: in.Quantity})
		}
		lines = append(lines, l)
	}
	_, err := create(ctx, tx, placement{
		brandID: p.BrandID, locationID: p.LocationID, visitID: p.VisitID, customerName: p.CustomerName, placedBy: &p.PlacedBy,
		requestID: p.ID, past: &past{id: p.ID, at: p.At},
	}, lines)
	return err
}
