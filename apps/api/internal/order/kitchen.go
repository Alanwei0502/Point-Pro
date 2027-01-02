package order

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/printer"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/ticket"
)

// kitchenTicket 是要印的廚房單。
type kitchenTicket struct {
	brandID, locationID, orderID uuid.UUID
	// heading 印在最上面，例如「取消」。新訂單是空的。
	heading string
	// item 有值時只印這一項的 quantity 份，否則印整張訂單沒有取消的餐點。
	item     uuid.UUID
	quantity int
	// unserved 只印還沒上的，上過的廚房不用再管。
	unserved bool
}

// printKitchen 把訂單依出餐區分開，各印一張，回傳印了幾張。沒有設定出單機的出餐區不印。
// 和訂單用同一個交易：訂單成立就一定有單子，訂單被拒絕就不會印。
func printKitchen(ctx context.Context, tx pgx.Tx, k kitchenTicket) (int, error) {
	q := dbgen.New(tx)
	rows, err := q.ListStationPrinters(ctx, k.locationID)
	if err != nil {
		return 0, fmt.Errorf("查詢廚房單的設定失敗：%w", err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	printerOf := map[uuid.UUID]uuid.UUID{} // 以出餐區 ID 為鍵，全部是 0 代表沒有分區
	for _, r := range rows {
		printerOf[orZero(r.StationID)] = r.PrinterID
	}
	stations, err := printer.Stations(ctx, q)
	if err != nil {
		return 0, err
	}
	head, err := q.GetKitchenOrder(ctx, dbgen.GetKitchenOrderParams{ID: k.orderID, LocationID: k.locationID})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, apierr.NotFound("order not found")
	}
	if err != nil {
		return 0, fmt.Errorf("查詢訂單失敗：%w", err)
	}
	orders := []apigen.Order{{Id: k.orderID}}
	if err := withItems(ctx, tx, orders); err != nil {
		return 0, err
	}

	// 下單之後才刪除的出餐區，餐點算在沒有分區的裡面。
	known := map[uuid.UUID]bool{}
	for _, s := range stations {
		known[s.Id] = true
	}
	lines := map[uuid.UUID][]ticket.Line{}
	for _, i := range orders[0].Items {
		quantity := i.Quantity - i.CancelledQuantity
		if k.item != uuid.Nil {
			quantity = 0
			if i.Id == k.item {
				quantity = k.quantity
			}
		}
		if quantity == 0 {
			continue
		}
		for _, d := range dishes(i) {
			quantity := quantity
			if k.unserved {
				quantity = d.remaining
			}
			if quantity == 0 {
				continue
			}
			station := orZero(d.station)
			if !known[station] {
				station = uuid.Nil
			}
			lines[station] = append(lines[station], d.lines(quantity)...)
		}
	}

	where := "外帶 " + deref(head.CustomerName)
	if head.CustomerName == nil {
		where = strings.Join(head.TableNames, "、")
	}
	printed := 0
	for _, s := range append(stations, apigen.Station{}) { // 最後一個是沒有分區的
		target, ok := printerOf[s.Id]
		if !ok || len(lines[s.Id]) == 0 {
			continue
		}
		var t ticket.Ticket
		if k.heading != "" {
			t.Lines = append(t.Lines, ticket.Line{Text: "【" + k.heading + "】", Size: ticket.Large})
		}
		t.Lines = append(t.Lines, ticket.Line{Text: where, Size: ticket.Large},
			ticket.Line{Text: strings.TrimSpace(fmt.Sprintf("#%d　%s　%s", head.Number, head.LocalTime, s.Name))})
		if head.PickupTime != "" { // 線上外帶：要在這之前做好
			t.Lines = append(t.Lines, ticket.Line{Text: head.PickupTime + " 取餐", Size: ticket.Large})
		}
		t.Lines = append(t.Lines, ticket.Line{Rule: true})
		t.Lines = append(t.Lines, lines[s.Id]...)
		if err := printer.Enqueue(ctx, q, k.brandID, target, t); err != nil {
			return 0, err
		}
		printed++
	}
	return printed, nil
}

// dish 是廚房要做的一道。
type dish struct {
	station         *uuid.UUID
	name, set, note string // set 是所屬的套餐
	options         []apigen.OrderItemOption
	remaining       int // 還沒上的份數
}

// dishes 把套餐分成裡面的每一道，各自送到自己的出餐區。備註是寫給整份套餐的，所以每一道都要看得到。
func dishes(i apigen.OrderItem) []dish {
	if len(i.Parts) == 0 {
		return []dish{{station: i.StationId, name: i.Name, note: i.Note, options: i.Options, remaining: i.Quantity - i.CancelledQuantity - i.ServedQuantity}}
	}
	var all []dish
	for _, p := range i.Parts {
		all = append(all, dish{station: p.StationId, name: p.Name, set: i.Name, note: i.Note, options: p.Options, remaining: p.Quantity - p.CancelledQuantity - p.ServedQuantity})
	}
	return all
}

// lines 是印出來的內容：數量在前，套餐名稱、選項與備註各自一行。廚房用不到價格。
func (d dish) lines(quantity int) []ticket.Line {
	lines := []ticket.Line{{Text: fmt.Sprintf("%d× %s", quantity, d.name), Size: ticket.Large}}
	if d.set != "" {
		lines = append(lines, ticket.Line{Text: "　" + d.set})
	}
	var options []string
	for _, o := range d.options {
		options = append(options, o.Name)
	}
	if len(options) > 0 {
		lines = append(lines, ticket.Line{Text: "　" + strings.Join(options, "、")})
	}
	if d.note != "" {
		lines = append(lines, ticket.Line{Text: "　備註：" + d.note})
	}
	return lines
}

// PrintCancelled 告訴廚房這張訂單還沒上的都不用做了。
func PrintCancelled(ctx context.Context, tx pgx.Tx, brandID, locationID, orderID uuid.UUID) error {
	_, err := printKitchen(ctx, tx, kitchenTicket{brandID: brandID, locationID: locationID, orderID: orderID, heading: "取消", unserved: true})
	return err
}

// ReprintOrder 補印廚房單，用在單子弄丟或看不清楚時。
func (h *Handler) ReprintOrder(ctx context.Context, req apigen.ReprintOrderRequestObject) (apigen.ReprintOrderResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		printed, err := printKitchen(ctx, tx, kitchenTicket{brandID: m.BrandID, locationID: l.ID, orderID: req.Order, heading: "補印"})
		if err == nil && printed == 0 {
			return apierr.Invalid("nothing_to_print", "no printer is set up for the items of this order")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return apigen.ReprintOrder204Response{}, nil
}

func orZero(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
