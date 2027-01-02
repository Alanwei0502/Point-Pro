package menu

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

// maxSetPicks 是一份套餐最多選幾道，和點餐時 picks 的上限相同。
const maxSetPicks = 20

// checkSet 檢查契約表達不了的套餐規則。
func checkSet(item *apigen.MenuItemInput) error {
	if len(item.SetGroups) > 0 && len(item.OptionGroups) > 0 {
		return apierr.Invalid("set_with_options", "a set meal cannot have option groups of its own")
	}
	picks := 0
	for _, g := range item.SetGroups {
		picks += g.Count
		seen := map[uuid.UUID]bool{}
		for _, c := range g.Choices {
			if seen[c.ItemId] {
				return apierr.Invalid("set_choice_repeated", "an item is listed twice in the same group")
			}
			seen[c.ItemId] = true
		}
	}
	if picks > maxSetPicks {
		return apierr.Invalid("set_too_many_picks", "a set meal has too many items to choose")
	}
	return nil
}

// loadSets 讀取每一份套餐的分組，以餐點 ID 為鍵。
func loadSets(ctx context.Context, q *dbgen.Queries) (map[uuid.UUID][]apigen.MenuSetGroup, error) {
	groups, err := q.ListSetGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("查詢套餐分組失敗：%w", err)
	}
	choices, err := q.ListSetChoices(ctx)
	if err != nil {
		return nil, fmt.Errorf("查詢套餐的選擇失敗：%w", err)
	}
	choicesOf := map[uuid.UUID][]apigen.MenuSetChoice{}
	for _, c := range choices {
		choicesOf[c.SetGroupID] = append(choicesOf[c.SetGroupID], apigen.MenuSetChoice{Id: c.ID, ItemId: c.MenuItemID, PriceDelta: int(c.PriceDelta)})
	}
	sets := map[uuid.UUID][]apigen.MenuSetGroup{}
	for _, g := range groups {
		sets[g.MenuItemID] = append(sets[g.MenuItemID], apigen.MenuSetGroup{
			Id: g.ID, Name: g.Name, Count: int(g.PickCount), Choices: orEmpty(choicesOf[g.ID]),
		})
	}
	return sets, nil
}

// saveSet 以送來的內容整組取代套餐的分組。和選項一樣沿用原有的 ID，顧客購物車裡的套餐才會繼續有效。
// 回傳加價有改的選擇。
func saveSet(ctx context.Context, q *dbgen.Queries, brandID, itemID uuid.UUID, groups []apigen.MenuSetGroupInput) ([]priceChange, error) {
	rows, err := q.ListItemSetIDs(ctx, itemID)
	if err != nil {
		return nil, fmt.Errorf("查詢原有的套餐分組失敗：%w", err)
	}
	knownGroups, knownChoices, before := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}, map[uuid.UUID]dbgen.ListItemSetIDsRow{}
	for _, r := range rows {
		knownGroups[r.GroupID], knownChoices[r.ChoiceID], before[r.ChoiceID] = true, true, r
	}
	var changes []priceChange
	if err := q.DeleteItemSetGroups(ctx, itemID); err != nil {
		return nil, fmt.Errorf("清除套餐分組失敗：%w", err)
	}
	for i, g := range groups {
		groupID, err := keepKnown(knownGroups, g.Id)
		if err != nil {
			return nil, err
		}
		if err := q.CreateSetGroup(ctx, dbgen.CreateSetGroupParams{
			ID: groupID, BrandID: brandID, MenuItemID: itemID, Name: g.Name, PickCount: int32(g.Count), Position: int32(i),
		}); err != nil {
			return nil, fmt.Errorf("儲存套餐分組失敗：%w", err)
		}
		for j, c := range g.Choices {
			choiceID, err := keepKnown(knownChoices, c.Id)
			if err != nil {
				return nil, err
			}
			err = q.CreateSetChoice(ctx, dbgen.CreateSetChoiceParams{
				ID: choiceID, BrandID: brandID, SetGroupID: groupID, MenuItemID: c.ItemId, PriceDelta: int32(c.PriceDelta), Position: int32(j),
			})
			if database.ViolatesForeignKey(err, "set_choices_item_fkey") {
				return nil, apierr.Conflict("menu_changed", "an item in the set meal no longer exists")
			}
			if err != nil {
				return nil, fmt.Errorf("儲存套餐的選擇失敗：%w", err)
			}
			// 換成別的餐點不算改價。
			if old, ok := before[choiceID]; ok && old.MenuItemID == c.ItemId && int(old.PriceDelta) != c.PriceDelta {
				changes = append(changes, priceChange{old.Name, int(old.PriceDelta), c.PriceDelta})
			}
		}
	}
	// 寫入之後才檢查：外鍵會鎖住被選的餐點，同時把它改成套餐的人要等這裡結束，反過來也一樣。
	nested, err := q.HasNestedSet(ctx)
	if err != nil {
		return nil, fmt.Errorf("檢查套餐失敗：%w", err)
	}
	if nested {
		return nil, apierr.Invalid("set_nested", "a set meal cannot contain another set meal")
	}
	return changes, nil
}

// requireNotInSet 在刪除餐點之前確認沒有套餐還在用。餐點已經鎖住，檢查之後不會有新的套餐加進來。
func requireNotInSet(ctx context.Context, q *dbgen.Queries, itemID uuid.UUID) error {
	sets, err := q.ListSetsWithItem(ctx, itemID)
	if err != nil {
		return fmt.Errorf("查詢使用中的套餐失敗：%w", err)
	}
	if len(sets) > 0 {
		return apierr.Conflict("item_in_set", "a set meal still includes this item").About(sets[0])
	}
	return nil
}

// limitSets 依門市的供應狀態調整套餐：不供應的選擇拿掉；某個分組全部不能點時，整份套餐算售完。
func limitSets(menu *apigen.Menu, availability map[uuid.UUID]dbgen.ItemAvailability) map[uuid.UUID]bool {
	soldOut := map[uuid.UUID]bool{}
	for _, c := range menu.Categories {
		for i := range c.Items {
			for g := range c.Items[i].SetGroups {
				group := &c.Items[i].SetGroups[g]
				visible, orderable := []apigen.MenuSetChoice{}, false
				for _, choice := range group.Choices {
					switch availability[choice.ItemId] {
					case dbgen.ItemAvailabilityHidden:
						continue
					case dbgen.ItemAvailabilitySoldOut:
					default:
						orderable = true
					}
					visible = append(visible, choice)
				}
				group.Choices = visible
				if !orderable {
					soldOut[c.Items[i].Id] = true
				}
			}
		}
	}
	return soldOut
}
