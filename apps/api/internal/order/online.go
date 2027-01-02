package order

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
)

// 線上外帶付清之後才成立訂單，所以檢查內容（Quote）與成立（CreateQuoted）是分開的兩步。

// Quote 檢查點的內容並算好價格，回傳之後用來成立訂單的內容。
func Quote(ctx context.Context, tx pgx.Tx, locationID uuid.UUID, input []apigen.OrderLineInput, expectedTotal int) ([]byte, error) {
	c, err := loadCatalog(ctx, dbgen.New(tx), locationID)
	if err != nil {
		return nil, err
	}
	lines, err := c.price(input, expectedTotal)
	if err != nil {
		return nil, err
	}
	quote, err := json.Marshal(lines)
	if err != nil {
		return nil, fmt.Errorf("轉換訂單內容失敗：%w", err)
	}
	return quote, nil
}

// CreateQuoted 照 Quote 的內容成立顧客自己點的外帶。顧客已經付款了，所以不再檢查菜單。
// 廚房單要等到該開始做的時候才印（PrintNew）。要先鎖住門市。
func CreateQuoted(ctx context.Context, tx pgx.Tx, brandID, locationID, requestID uuid.UUID, customerName string, quote []byte) (uuid.UUID, error) {
	lines, err := parseQuote(quote)
	if err != nil {
		return uuid.Nil, err
	}
	return create(ctx, tx, placement{brandID: brandID, locationID: locationID, customerName: &customerName, requestID: requestID}, lines)
}

// QuotedItems 是還沒成立的訂單內容，格式和成立之後相同。
func QuotedItems(quote []byte) ([]apigen.OrderItem, error) {
	lines, err := parseQuote(quote)
	if err != nil {
		return nil, err
	}
	items := make([]apigen.OrderItem, 0, len(lines))
	for _, l := range lines {
		item := apigen.OrderItem{Name: l.Name, Options: l.Options, UnitPrice: l.UnitPrice, Quantity: l.Quantity, Note: l.Note, Parts: []apigen.OrderItemPart{}}
		for _, p := range l.Parts {
			item.Parts = append(item.Parts, apigen.OrderItemPart{Name: p.Name, Options: p.Options, Quantity: p.Quantity})
		}
		items = append(items, item)
	}
	return items, nil
}

// Items 查出一張訂單的品項與進度。
func Items(ctx context.Context, tx pgx.Tx, orderID uuid.UUID) ([]apigen.OrderItem, error) {
	orders := []apigen.Order{{Id: orderID}}
	err := withItems(ctx, tx, orders)
	return orders[0].Items, err
}

func parseQuote(quote []byte) (lines []line, err error) {
	if err := json.Unmarshal(quote, &lines); err != nil {
		return nil, fmt.Errorf("訂單內容的格式不正確：%w", err)
	}
	return lines, nil
}
