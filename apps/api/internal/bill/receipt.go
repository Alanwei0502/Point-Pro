package bill

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/audit"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/order"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/printer"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/ticket"
)

// counterWork 是一張帳單要在櫃台做的事。
type counterWork struct {
	billID          uuid.UUID
	receipt, drawer bool
}

// atCounter 印明細、開錢櫃，和結帳或作廢用同一個交易：沒有成功就不會印，也不會開。
// 門市沒有設定出單機時什麼都不做，不能因此擋下結帳。
func atCounter(ctx context.Context, tx pgx.Tx, l dbgen.Location, w counterWork) error {
	if !w.receipt && !w.drawer {
		return nil
	}
	q := dbgen.New(tx)
	counter, err := printer.CounterOf(ctx, q, l.ID)
	if err != nil || counter == nil {
		return err
	}
	var t *ticket.Ticket
	if w.receipt {
		if t, err = receipt(ctx, tx, l, w.billID); err != nil {
			return err
		}
	}
	return counter.Send(ctx, q, l.BrandID, t, w.drawer)
}

// receipt 是一張帳單的明細。金額用帳單記下的，不重新計算。
func receipt(ctx context.Context, tx pgx.Tx, l dbgen.Location, billID uuid.UUID) (*ticket.Ticket, error) {
	b, err := dbgen.New(tx).GetReceipt(ctx, dbgen.GetReceiptParams{ID: billID, LocationID: l.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apierr.NotFound("bill not found")
	}
	if err != nil {
		return nil, fmt.Errorf("查詢帳單失敗：%w", err)
	}
	if b.Voided {
		// 作廢之後訂單可能改過，印出來的餐點會和當時的金額對不起來。
		return nil, apierr.Conflict("bill_voided", "the bill has been voided")
	}
	where := strings.Join(b.TableNames, "、")
	var orders []apigen.Order
	if b.OrderID != nil {
		where = fmt.Sprintf("外帶 #%d", *b.OrderNumber)
		if b.CustomerName != nil && *b.CustomerName != "" {
			where += "　" + *b.CustomerName
		}
		o, err := order.Takeout(ctx, tx, l.ID, *b.OrderID)
		if err != nil {
			return nil, err
		}
		orders = []apigen.Order{o}
	} else if orders, err = order.OfVisit(ctx, tx, *b.VisitID); err != nil {
		return nil, err
	}

	var only map[uuid.UUID]int // 依品項拆帳時，這一份的餐點；nil 是整桌的
	if b.ShareID != nil {
		where += fmt.Sprintf("（%d／%d）", *b.ShareNumber, *b.ShareParts)
		items, err := dbgen.New(tx).ListBillShareItems(ctx, []uuid.UUID{*b.ShareID})
		if err != nil {
			return nil, fmt.Errorf("查詢拆帳的品項失敗：%w", err)
		}
		for _, i := range items {
			if only == nil {
				only = map[uuid.UUID]int{}
			}
			only[i.OrderItemID] = int(i.Quantity)
		}
	}

	t := ticket.Ticket{Lines: []ticket.Line{
		{Text: b.BrandName, Size: ticket.Large}, {Text: l.Name}, {Text: "結帳明細"}, {Rule: true},
		{Text: where}, {Text: b.LocalTime}, {Rule: true},
	}}
	for _, o := range orders {
		for _, i := range o.Items {
			quantity := i.Quantity - i.CancelledQuantity
			if only != nil {
				quantity = only[i.Id]
			}
			if quantity == 0 {
				continue
			}
			t.Lines = append(t.Lines, ticket.Line{Text: fmt.Sprintf("%d× %s", quantity, i.Name), Right: dollars(quantity * i.UnitPrice)})
			var options []string
			for _, o := range i.Options {
				options = append(options, o.Name)
			}
			if len(options) > 0 {
				t.Lines = append(t.Lines, ticket.Line{Text: "　" + strings.Join(options, "、"), Size: ticket.Small})
			}
			for _, p := range i.Parts {
				text := "　" + p.Name
				for n, o := range p.Options {
					if n == 0 {
						text += "："
					} else {
						text += "、"
					}
					text += o.Name
				}
				t.Lines = append(t.Lines, ticket.Line{Text: text, Size: ticket.Small})
			}
		}
	}
	t.Lines = append(t.Lines, ticket.Line{Rule: true})
	evenly := b.ShareID != nil && only == nil
	switch {
	case evenly:
		// 上面列的是整桌的餐點，所以不列這一份分攤的折扣與服務費，免得和餐點對不起來。
		t.Lines = append(t.Lines, ticket.Line{Text: "整桌合計", Right: dollars(int(b.TableTotal))},
			ticket.Line{Text: fmt.Sprintf("均分 %d 份", *b.ShareParts)})
	case b.DiscountName != nil || b.ServiceCharge > 0:
		t.Lines = append(t.Lines, ticket.Line{Text: "小計", Right: dollars(int(b.Total - b.ServiceCharge + b.Discount))})
	}
	if b.DiscountName != nil && !evenly {
		t.Lines = append(t.Lines, ticket.Line{Text: *b.DiscountName, Right: "-" + dollars(int(b.Discount))})
	}
	if b.ServiceCharge > 0 && !evenly {
		t.Lines = append(t.Lines, ticket.Line{Text: "服務費", Right: dollars(int(b.ServiceCharge))})
	}
	t.Lines = append(t.Lines,
		ticket.Line{Text: "總計", Right: dollars(int(b.Total)), Size: ticket.Large},
		ticket.Line{Text: "付款方式", Right: methodText(b.Method, b.MethodName)},
		ticket.Line{Rule: true}, ticket.Line{Text: "非統一發票"},
	)
	return &t, nil
}

func methodText(m dbgen.PaymentMethod, custom *string) string {
	switch {
	case custom != nil:
		return *custom
	case m == dbgen.PaymentMethodCash:
		return "現金"
	case m == dbgen.PaymentMethodCard:
		return "信用卡"
	default:
		return "LINE Pay"
	}
}

func dollars(amount int) string {
	return message.NewPrinter(language.TraditionalChinese).Sprintf("$%d", amount)
}

// PrintReceipt 補印結帳明細。不會打開錢櫃。
func (h *Handler) PrintReceipt(ctx context.Context, req apigen.PrintReceiptRequestObject) (apigen.PrintReceiptResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		t, err := receipt(ctx, tx, l, req.Bill)
		if err != nil {
			return err
		}
		q := dbgen.New(tx)
		counter, err := requireCounter(ctx, q, l.ID)
		if err != nil {
			return err
		}
		return counter.Send(ctx, q, m.BrandID, t, false)
	})
	if err != nil {
		return nil, err
	}
	return apigen.PrintReceipt204Response{}, nil
}

// OpenCashDrawer 不結帳直接開錢櫃，例如換零錢。沒有收款紀錄可以對照，所以每一次都記下是誰開的。
func (h *Handler) OpenCashDrawer(ctx context.Context, req apigen.OpenCashDrawerRequestObject) (apigen.OpenCashDrawerResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		counter, err := requireCounter(ctx, q, l.ID)
		if err != nil {
			return err
		}
		if counter.Offline {
			return apierr.Conflict("drawer_offline", "the printer connected to the drawer is offline")
		}
		if err := counter.Send(ctx, q, m.BrandID, nil, true); err != nil {
			return err
		}
		return audit.Record(ctx, tx, m, audit.DrawerOpened, audit.Detail{"location": l.Name})
	})
	if err != nil {
		return nil, err
	}
	return apigen.OpenCashDrawer204Response{}, nil
}

func requireCounter(ctx context.Context, q *dbgen.Queries, locationID uuid.UUID) (*printer.Counter, error) {
	counter, err := printer.CounterOf(ctx, q, locationID)
	if err == nil && counter == nil {
		return nil, apierr.Invalid("receipt_printer_missing", "no receipt printer is set up")
	}
	return counter, err
}
