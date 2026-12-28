// Package order 處理點餐與訂單。
package order

import (
	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
)

// catalog 是門市目前可以點的菜單。
type catalog struct {
	items       map[uuid.UUID]dbgen.MenuItem
	groups      map[uuid.UUID][]dbgen.OptionGroup // 以餐點 ID 為鍵
	options     map[uuid.UUID][]dbgen.Option      // 以選項群組 ID 為鍵
	unavailable map[uuid.UUID]bool
}

// line 是檢查過、算好價格的一行，內容都是下單當時的快照。
type line struct {
	itemID    uuid.UUID
	name      string
	options   []apigen.OrderItemOption
	unitPrice int
	quantity  int
	note      string
}

// price 檢查點的內容並計算價格。價格一律由伺服器依菜單計算，不使用顧客傳來的金額；
// 顧客看到的總額和現在算出來的不同時拒絕，不會默默用新的價格成立。
func (c catalog) price(input []apigen.OrderLineInput, expectedTotal int) ([]line, error) {
	lines := make([]line, 0, len(input))
	total := 0
	for _, in := range input {
		item, ok := c.items[in.ItemId]
		if !ok || c.unavailable[in.ItemId] {
			return nil, apierr.Conflict("item_unavailable", "an item is no longer available")
		}
		l := line{
			itemID: item.ID, name: item.Name, unitPrice: int(item.Price),
			quantity: in.Quantity, note: in.Note, options: []apigen.OrderItemOption{},
		}
		if err := c.choose(&l, in.OptionIds); err != nil {
			return nil, err
		}
		total += l.unitPrice * l.quantity
		lines = append(lines, l)
	}
	if total != expectedTotal {
		return nil, apierr.Conflict("price_changed", "the menu price has changed")
	}
	return lines, nil
}

// choose 把選項加進 l。每個群組選的數量要符合規定，也不能有不屬於這道餐點的選項。
func (c catalog) choose(l *line, optionIDs []uuid.UUID) error {
	invalid := apierr.Invalid("option_selection_invalid", "selected options do not match the item")
	chosen := map[uuid.UUID]bool{}
	for _, id := range optionIDs {
		if chosen[id] {
			return invalid
		}
		chosen[id] = true
	}
	for _, g := range c.groups[l.itemID] {
		count := 0
		for _, o := range c.options[g.ID] {
			if !chosen[o.ID] {
				continue
			}
			delete(chosen, o.ID)
			count++
			l.unitPrice += int(o.PriceDelta)
			l.options = append(l.options, apigen.OrderItemOption{Group: g.Name, Name: o.Name, PriceDelta: int(o.PriceDelta)})
		}
		if count < int(g.MinSelect) || count > int(g.MaxSelect) {
			return invalid
		}
	}
	if len(chosen) > 0 {
		return invalid
	}
	return nil
}
