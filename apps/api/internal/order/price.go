// Package order 處理點餐與訂單。
package order

import (
	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// catalog 是門市目前可以點的菜單。
type catalog struct {
	items       map[uuid.UUID]dbgen.MenuItem
	groups      map[uuid.UUID][]dbgen.OptionGroup // 以餐點 ID 為鍵
	options     map[uuid.UUID][]dbgen.Option      // 以選項群組 ID 為鍵
	setGroups   map[uuid.UUID][]dbgen.SetGroup    // 以餐點 ID 為鍵，有的就是套餐
	setChoices  map[uuid.UUID][]dbgen.SetChoice   // 以套餐分組 ID 為鍵
	unavailable map[uuid.UUID]bool
}

// line 是檢查過、算好價格的一行，內容都是下單當時的快照。
// 線上外帶付款之前先存成 JSON（見 Quote），所以欄位是公開的。
type line struct {
	id        *uuid.UUID               // 離線收銀補傳時由裝置產生
	ItemID    uuid.UUID                `json:"itemId"`
	Name      string                   `json:"name"`
	Options   []apigen.OrderItemOption `json:"options"`
	UnitPrice int                      `json:"unitPrice"`
	Quantity  int                      `json:"quantity"`
	Note      string                   `json:"note"`
	Parts     []line                   `json:"parts,omitempty"` // 套餐裡的每一道，金額已經算在套餐的 UnitPrice 裡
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
			ItemID: item.ID, Name: item.Name, UnitPrice: int(item.Price),
			Quantity: in.Quantity, Note: in.Note, Options: []apigen.OrderItemOption{},
		}
		if err := c.choose(&l, in.OptionIds); err != nil {
			return nil, err
		}
		if err := c.pick(&l, in.Picks); err != nil {
			return nil, err
		}
		total += l.UnitPrice * l.Quantity
		lines = append(lines, l)
	}
	if total != expectedTotal {
		return nil, apierr.Conflict("price_changed", "the menu price has changed")
	}
	return lines, nil
}

// pick 把套餐裡選的每一道加進 l，依分組的順序排列。不是套餐的不能有。
func (c catalog) pick(l *line, picks []apigen.SetPick) error {
	matched := 0
	for _, g := range c.setGroups[l.ItemID] {
		choices := map[uuid.UUID]dbgen.SetChoice{}
		for _, choice := range c.setChoices[g.ID] {
			choices[choice.ID] = choice
		}
		count := 0
		for _, p := range picks {
			choice, ok := choices[p.ChoiceId]
			if !ok {
				continue
			}
			count++
			if c.unavailable[choice.MenuItemID] {
				return apierr.Conflict("item_unavailable", "an item is no longer available")
			}
			part := line{ItemID: choice.MenuItemID, Name: c.items[choice.MenuItemID].Name, Quantity: l.Quantity, Options: []apigen.OrderItemOption{}}
			if err := c.choose(&part, p.OptionIds); err != nil {
				return err
			}
			l.UnitPrice += int(choice.PriceDelta) + part.UnitPrice // 這時候的 UnitPrice 是選項的加價
			part.UnitPrice = 0
			l.Parts = append(l.Parts, part)
		}
		if count != int(g.PickCount) {
			return errSelection
		}
		matched += count
	}
	if matched != len(picks) {
		return errSelection
	}
	return nil
}

var errSelection = apierr.Invalid("option_selection_invalid", "selected options do not match the item")

// choose 把選項加進 l。每個群組選的數量要符合規定，也不能有不屬於這道餐點的選項。
func (c catalog) choose(l *line, optionIDs []uuid.UUID) error {
	chosen := map[uuid.UUID]bool{}
	for _, id := range optionIDs {
		if chosen[id] {
			return errSelection
		}
		chosen[id] = true
	}
	for _, g := range c.groups[l.ItemID] {
		count := 0
		for _, o := range c.options[g.ID] {
			if !chosen[o.ID] {
				continue
			}
			delete(chosen, o.ID)
			count++
			l.UnitPrice += int(o.PriceDelta)
			l.Options = append(l.Options, apigen.OrderItemOption{Group: g.Name, Name: o.Name, PriceDelta: int(o.PriceDelta)})
		}
		if count < int(g.MinSelect) || count > int(g.MaxSelect) {
			return errSelection
		}
	}
	if len(chosen) > 0 {
		return errSelection
	}
	return nil
}
