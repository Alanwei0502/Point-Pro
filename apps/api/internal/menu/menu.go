// Package menu 處理品牌的菜單，以及各門市的供應狀態。
package menu

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// Images 簽發圖片的上傳許可，並刪除圖片。正式的實作在 platform/objectstore。
type Images interface {
	PresignUpload(ctx context.Context, key, contentType string, size int64) (string, error)
	PublicURL(key string) string
	Delete(ctx context.Context, key string) error
}

// Load 讀取整份菜單。每張表各查一次再組合，不會隨餐點數量增加查詢次數（N+1）。
func Load(ctx context.Context, tx pgx.Tx, images Images) (apigen.Menu, error) {
	q := dbgen.New(tx)
	categories, err := q.ListMenuCategories(ctx)
	if err != nil {
		return apigen.Menu{}, fmt.Errorf("查詢分類失敗：%w", err)
	}
	items, err := q.ListMenuItems(ctx)
	if err != nil {
		return apigen.Menu{}, fmt.Errorf("查詢餐點失敗：%w", err)
	}
	groups, err := q.ListOptionGroups(ctx)
	if err != nil {
		return apigen.Menu{}, fmt.Errorf("查詢選項群組失敗：%w", err)
	}
	options, err := q.ListOptions(ctx)
	if err != nil {
		return apigen.Menu{}, fmt.Errorf("查詢選項失敗：%w", err)
	}

	sets, err := loadSets(ctx, q)
	if err != nil {
		return apigen.Menu{}, err
	}

	// 由內往外組合。每一層的查詢都已經排好順序，依序加入就會維持順序。
	optionsOf := map[uuid.UUID][]apigen.MenuOption{}
	for _, o := range options {
		optionsOf[o.OptionGroupID] = append(optionsOf[o.OptionGroupID], apigen.MenuOption{Id: o.ID, Name: o.Name, PriceDelta: int(o.PriceDelta)})
	}
	groupsOf := map[uuid.UUID][]apigen.MenuOptionGroup{}
	for _, g := range groups {
		groupsOf[g.MenuItemID] = append(groupsOf[g.MenuItemID], apigen.MenuOptionGroup{
			Id: g.ID, Name: g.Name, MinSelect: int(g.MinSelect), MaxSelect: int(g.MaxSelect), Options: optionsOf[g.ID],
		})
	}
	itemsOf := map[uuid.UUID][]apigen.MenuItem{}
	for _, i := range items {
		item := apigen.MenuItem{
			Id: i.ID, Name: i.Name, Description: i.Description, Price: int(i.Price),
			ImageKey: i.ImageKey, OptionGroups: orEmpty(groupsOf[i.ID]), SetGroups: orEmpty(sets[i.ID]),
		}
		if i.ImageKey != nil {
			url := images.PublicURL(*i.ImageKey)
			item.ImageUrl = &url
		}
		itemsOf[i.CategoryID] = append(itemsOf[i.CategoryID], item)
	}
	menu := apigen.Menu{Categories: make([]apigen.MenuCategory, 0, len(categories))}
	for _, c := range categories {
		menu.Categories = append(menu.Categories, apigen.MenuCategory{Id: c.ID, Name: c.Name, StationId: c.StationID, Items: orEmpty(itemsOf[c.ID])})
	}
	return menu, nil
}

// ShopMenu 是顧客在某家門市看到的菜單。
type ShopMenu struct {
	Categories     []apigen.MenuCategory
	SoldOutItemIDs []uuid.UUID
}

// OfLocation 讀取顧客看到的門市菜單：不供應的餐點與空的分類都不出現，售完的另外標示。
func OfLocation(ctx context.Context, tx pgx.Tx, images Images, locationID uuid.UUID) (ShopMenu, error) {
	menu, err := Load(ctx, tx, images)
	if err != nil {
		return ShopMenu{}, err
	}
	rows, err := dbgen.New(tx).ListAvailability(ctx, locationID)
	if err != nil {
		return ShopMenu{}, fmt.Errorf("查詢供應狀態失敗：%w", err)
	}
	availability := make(map[uuid.UUID]dbgen.ItemAvailability, len(rows))
	for _, r := range rows {
		availability[r.MenuItemID] = r.Availability
	}
	unorderable := limitSets(&menu, availability)
	shop := ShopMenu{Categories: []apigen.MenuCategory{}, SoldOutItemIDs: []uuid.UUID{}}
	for _, c := range menu.Categories {
		visible := []apigen.MenuItem{}
		for _, item := range c.Items {
			switch availability[item.Id] {
			case dbgen.ItemAvailabilityHidden:
				continue
			case dbgen.ItemAvailabilitySoldOut:
				unorderable[item.Id] = true
			}
			if unorderable[item.Id] {
				shop.SoldOutItemIDs = append(shop.SoldOutItemIDs, item.Id)
			}
			visible = append(visible, item)
		}
		if len(visible) > 0 {
			shop.Categories = append(shop.Categories, apigen.MenuCategory{Id: c.Id, Name: c.Name, Items: visible})
		}
	}
	return shop, nil
}

// orEmpty 讓沒有資料時的 JSON 是 []，不是 null。
func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// checkOptionGroups 檢查契約表達不了的規則：必須選得到規定的數量。
func checkOptionGroups(groups []apigen.MenuOptionGroupInput) error {
	for _, g := range groups {
		if err := checkSelectRange(g.MinSelect, g.MaxSelect, len(g.Options)); err != nil {
			return err
		}
	}
	return nil
}

func checkSelectRange(minSelect, maxSelect, options int) error {
	if minSelect > maxSelect || maxSelect > options {
		return apierr.Invalid("option_group_range", "option group select range does not match its options")
	}
	return nil
}

// keepKnown 決定儲存時的 ID：沿用這道餐點原有的 ID，其他一律產生新的。
// 沿用 ID 是為了只改價格時，顧客購物車裡已經選的選項仍然有效；
// 不直接相信傳進來的 ID，否則可以指定成別的資料的 ID。同一個 ID 只能用一次。
func keepKnown(known map[uuid.UUID]bool, requested *uuid.UUID) (uuid.UUID, error) {
	if requested != nil && known[*requested] {
		delete(known, *requested)
		return *requested, nil
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("產生 ID 失敗：%w", err)
	}
	return id, nil
}
