package menu

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/live"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
)

// Handler 處理菜單的 API。
type Handler struct {
	db     database.Beginner
	images Images
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner, images Images) *Handler {
	return &Handler{db: db, images: images}
}

func (h *Handler) asAdmin(ctx context.Context, brandSlug string, fn func(q *dbgen.Queries, m access.Member) error) error {
	return access.InBrand(ctx, h.db, brandSlug, func(tx pgx.Tx, m access.Member) error {
		if err := m.RequireAdmin(); err != nil {
			return err
		}
		return fn(dbgen.New(tx), m)
	})
}

// changeMenu 修改菜單，並通知品牌的每一家門市：店員代點的畫面要馬上看到新的價格。
func (h *Handler) changeMenu(ctx context.Context, brandSlug string, fn func(q *dbgen.Queries, m access.Member) error) error {
	return h.asAdmin(ctx, brandSlug, func(q *dbgen.Queries, m access.Member) error {
		if err := fn(q, m); err != nil {
			return err
		}
		return live.PublishBrand(ctx, q, m.BrandID)
	})
}

// GetMenu 回傳整份菜單，成員都可以看。
func (h *Handler) GetMenu(ctx context.Context, req apigen.GetMenuRequestObject) (apigen.GetMenuResponseObject, error) {
	var menu apigen.Menu
	err := access.InBrand(ctx, h.db, req.Brand, func(tx pgx.Tx, _ access.Member) (err error) {
		menu, err = h.load(ctx, tx)
		return err
	})
	if err != nil {
		return nil, err
	}
	return apigen.GetMenu200JSONResponse(menu), nil
}

// CreateMenuCategory 新增分類。
func (h *Handler) CreateMenuCategory(ctx context.Context, req apigen.CreateMenuCategoryRequestObject) (apigen.CreateMenuCategoryResponseObject, error) {
	var id uuid.UUID
	err := h.changeMenu(ctx, req.Brand, func(q *dbgen.Queries, m access.Member) (err error) {
		id, err = q.CreateMenuCategory(ctx, dbgen.CreateMenuCategoryParams{BrandID: m.BrandID, Name: req.Body.Name})
		return err
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreateMenuCategory201JSONResponse{Id: id}, nil
}

// RenameMenuCategory 修改分類名稱。
func (h *Handler) RenameMenuCategory(ctx context.Context, req apigen.RenameMenuCategoryRequestObject) (apigen.RenameMenuCategoryResponseObject, error) {
	err := h.changeMenu(ctx, req.Brand, func(q *dbgen.Queries, _ access.Member) error {
		n, err := q.RenameMenuCategory(ctx, dbgen.RenameMenuCategoryParams{ID: req.Category, Name: req.Body.Name})
		return mustAffect(n, err, "category not found")
	})
	if err != nil {
		return nil, err
	}
	return apigen.RenameMenuCategory204Response{}, nil
}

// DeleteMenuCategory 刪除沒有餐點的分類。
func (h *Handler) DeleteMenuCategory(ctx context.Context, req apigen.DeleteMenuCategoryRequestObject) (apigen.DeleteMenuCategoryResponseObject, error) {
	err := h.changeMenu(ctx, req.Brand, func(q *dbgen.Queries, _ access.Member) error {
		n, err := q.DeleteMenuCategory(ctx, req.Category)
		if database.ViolatesForeignKey(err, "menu_items_category_fkey") {
			return apierr.Conflict("category_not_empty", "category still has items")
		}
		return mustAffect(n, err, "category not found")
	})
	if err != nil {
		return nil, err
	}
	return apigen.DeleteMenuCategory204Response{}, nil
}

// OrderMenu 調整分類，或某個分類底下餐點的順序。
func (h *Handler) OrderMenu(ctx context.Context, req apigen.OrderMenuRequestObject) (apigen.OrderMenuResponseObject, error) {
	err := h.changeMenu(ctx, req.Brand, func(q *dbgen.Queries, _ access.Member) error {
		var n int64
		var err error
		if req.Body.CategoryId == nil {
			n, err = q.OrderMenuCategories(ctx, req.Body.Ids)
		} else {
			n, err = q.OrderMenuItems(ctx, dbgen.OrderMenuItemsParams{Ids: req.Body.Ids, CategoryID: *req.Body.CategoryId})
		}
		if err != nil {
			return fmt.Errorf("調整順序失敗：%w", err)
		}
		// 別人剛好刪除或移動了餐點：請使用者重新整理，不要只排一部分。
		if n != int64(len(req.Body.Ids)) {
			return apierr.Conflict("menu_changed", "menu has changed, please reload")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.OrderMenu204Response{}, nil
}

// CreateMenuItem 新增餐點。
func (h *Handler) CreateMenuItem(ctx context.Context, req apigen.CreateMenuItemRequestObject) (apigen.CreateMenuItemResponseObject, error) {
	var id uuid.UUID
	err := h.changeMenu(ctx, req.Brand, func(q *dbgen.Queries, m access.Member) error {
		if err := checkItem(m.BrandID, req.Body); err != nil {
			return err
		}
		var err error
		id, err = q.CreateMenuItem(ctx, dbgen.CreateMenuItemParams{
			BrandID: m.BrandID, CategoryID: req.Body.CategoryId, Name: req.Body.Name,
			Description: req.Body.Description, Price: int32(req.Body.Price), ImageKey: req.Body.ImageKey,
		})
		if err != nil {
			return categoryError(err)
		}
		return saveOptions(ctx, q, m.BrandID, id, req.Body.OptionGroups)
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreateMenuItem201JSONResponse{Id: id}, nil
}

// UpdateMenuItem 儲存餐點，選項群組以送來的內容整組取代。
func (h *Handler) UpdateMenuItem(ctx context.Context, req apigen.UpdateMenuItemRequestObject) (apigen.UpdateMenuItemResponseObject, error) {
	var unused string
	err := h.changeMenu(ctx, req.Brand, func(q *dbgen.Queries, m access.Member) error {
		if err := checkItem(m.BrandID, req.Body); err != nil {
			return err
		}
		before, err := lockImage(ctx, q, req.Item)
		if err != nil {
			return err
		}
		n, err := q.UpdateMenuItem(ctx, dbgen.UpdateMenuItemParams{
			ID: req.Item, CategoryID: req.Body.CategoryId, Name: req.Body.Name,
			Description: req.Body.Description, Price: int32(req.Body.Price), ImageKey: req.Body.ImageKey,
		})
		if err := mustAffect(n, categoryError(err), "item not found"); err != nil {
			return err
		}
		if unused, err = unusedImage(ctx, q, before); err != nil {
			return err
		}
		return saveOptions(ctx, q, m.BrandID, req.Item, req.Body.OptionGroups)
	})
	if err != nil {
		return nil, err
	}
	h.deleteImage(ctx, unused)
	return apigen.UpdateMenuItem204Response{}, nil
}

// DeleteMenuItem 刪除餐點。已經成立的訂單存的是當時的品名與價格，不受影響。
func (h *Handler) DeleteMenuItem(ctx context.Context, req apigen.DeleteMenuItemRequestObject) (apigen.DeleteMenuItemResponseObject, error) {
	var unused string
	err := h.changeMenu(ctx, req.Brand, func(q *dbgen.Queries, _ access.Member) error {
		image, err := lockImage(ctx, q, req.Item)
		if err != nil {
			return err
		}
		n, err := q.DeleteMenuItem(ctx, req.Item)
		if err := mustAffect(n, err, "item not found"); err != nil {
			return err
		}
		unused, err = unusedImage(ctx, q, image)
		return err
	})
	if err != nil {
		return nil, err
	}
	h.deleteImage(ctx, unused)
	return apigen.DeleteMenuItem204Response{}, nil
}

func lockImage(ctx context.Context, q *dbgen.Queries, item uuid.UUID) (*string, error) {
	key, err := q.LockMenuItemImage(ctx, item)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apierr.NotFound("item not found")
	}
	if err != nil {
		return nil, fmt.Errorf("查詢餐點圖片失敗：%w", err)
	}
	return key, nil
}

// unusedImage 在修改之後確認原本的圖片還有沒有餐點在用，沒有的話回傳它的 key。
func unusedImage(ctx context.Context, q *dbgen.Queries, before *string) (string, error) {
	if before == nil {
		return "", nil
	}
	used, err := q.ImageInUse(ctx, *before)
	if err != nil {
		return "", fmt.Errorf("查詢圖片是否使用中失敗：%w", err)
	}
	if used {
		return "", nil
	}
	return *before, nil
}

// deleteImage 要在交易 commit 之後才呼叫：S3 的刪除不能復原。
// 失敗只記錄下來，菜單已經存好了，多留一張圖片沒有影響。
func (h *Handler) deleteImage(ctx context.Context, key string) {
	if key == "" {
		return
	}
	// 使用者剛好離開頁面時也要刪完。
	if err := h.images.Delete(context.WithoutCancel(ctx), key); err != nil {
		slog.WarnContext(ctx, "delete image failed", "key", key, "error", err)
	}
}

// CreateImageUpload 產生餐點圖片的上傳網址。
func (h *Handler) CreateImageUpload(ctx context.Context, req apigen.CreateImageUploadRequestObject) (apigen.CreateImageUploadResponseObject, error) {
	var res apigen.CreateImageUpload200JSONResponse
	err := h.asAdmin(ctx, req.Brand, func(_ *dbgen.Queries, m access.Member) error {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("產生圖片 ID 失敗：%w", err)
		}
		contentType := string(req.Body.ContentType)
		key := imagePrefix(m.BrandID) + id.String() + "." + strings.TrimPrefix(contentType, "image/")
		url, err := h.images.PresignUpload(ctx, key, contentType, int64(req.Body.Size))
		if err != nil {
			return err
		}
		res = apigen.CreateImageUpload200JSONResponse{ImageKey: key, UploadUrl: url, ImageUrl: h.images.PublicURL(key)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// GetAvailability 回傳門市裡不是「供應中」的餐點。
func (h *Handler) GetAvailability(ctx context.Context, req apigen.GetAvailabilityRequestObject) (apigen.GetAvailabilityResponseObject, error) {
	res := apigen.GetAvailability200JSONResponse{}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, location dbgen.Location) error {
		rows, err := dbgen.New(tx).ListAvailability(ctx, location.ID)
		if err != nil {
			return fmt.Errorf("查詢供應狀態失敗：%w", err)
		}
		for _, r := range rows {
			res = append(res, apigen.ItemAvailability{ItemId: r.MenuItemID, Availability: apigen.Availability(r.Availability)})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SetAvailability 設定餐點在這家門市的供應狀態。能存取門市的人都可以改。
func (h *Handler) SetAvailability(ctx context.Context, req apigen.SetAvailabilityRequestObject) (apigen.SetAvailabilityResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, location dbgen.Location) error {
		q := dbgen.New(tx)
		n, err := q.SetAvailability(ctx, dbgen.SetAvailabilityParams{
			LocationID: location.ID, MenuItemID: req.Item, Availability: dbgen.ItemAvailability(req.Body.Availability),
		})
		if err := mustAffect(n, err, "item not found"); err != nil {
			return err
		}
		return live.Publish(ctx, q, location.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetAvailability204Response{}, nil
}

// GetShopMenu 是顧客看到的門市菜單：不供應的餐點與空的分類都不出現，售完的另外標示。
func (h *Handler) GetShopMenu(ctx context.Context, req apigen.GetShopMenuRequestObject) (apigen.GetShopMenuResponseObject, error) {
	var res apigen.GetShopMenu200JSONResponse
	err := access.InShop(ctx, h.db, req.Brand, func(tx pgx.Tx, brand dbgen.PublicBrand) error {
		location, err := access.ShopLocation(ctx, tx, req.Location)
		if err != nil {
			return err
		}
		menu, err := h.load(ctx, tx)
		if err != nil {
			return err
		}
		rows, err := dbgen.New(tx).ListAvailability(ctx, location.ID)
		if err != nil {
			return fmt.Errorf("查詢供應狀態失敗：%w", err)
		}
		availability := make(map[uuid.UUID]dbgen.ItemAvailability, len(rows))
		for _, r := range rows {
			availability[r.MenuItemID] = r.Availability
		}
		res = apigen.GetShopMenu200JSONResponse{
			BrandName: brand.Name, LocationName: location.Name,
			Categories: []apigen.MenuCategory{}, SoldOutItemIds: []uuid.UUID{},
		}
		for _, c := range menu.Categories {
			visible := []apigen.MenuItem{}
			for _, item := range c.Items {
				switch availability[item.Id] {
				case dbgen.ItemAvailabilityHidden:
					continue
				case dbgen.ItemAvailabilitySoldOut:
					res.SoldOutItemIds = append(res.SoldOutItemIds, item.Id)
				}
				visible = append(visible, item)
			}
			if len(visible) > 0 {
				res.Categories = append(res.Categories, apigen.MenuCategory{Id: c.Id, Name: c.Name, Items: visible})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func imagePrefix(brandID uuid.UUID) string { return "brands/" + brandID.String() + "/menu/" }

func checkItem(brandID uuid.UUID, item *apigen.MenuItemInput) error {
	// 只接受自己品牌上傳的圖片。
	if item.ImageKey != nil && !strings.HasPrefix(*item.ImageKey, imagePrefix(brandID)) {
		return apierr.Invalid("invalid_image", "image does not belong to this brand")
	}
	return checkOptionGroups(item.OptionGroups)
}

func saveOptions(ctx context.Context, q *dbgen.Queries, brandID, itemID uuid.UUID, groups []apigen.MenuOptionGroupInput) error {
	rows, err := q.ListItemOptionIDs(ctx, itemID)
	if err != nil {
		return fmt.Errorf("查詢原有的選項失敗：%w", err)
	}
	knownGroups, knownOptions := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for _, r := range rows {
		knownGroups[r.GroupID], knownOptions[r.OptionID] = true, true
	}
	if err := q.DeleteItemOptionGroups(ctx, itemID); err != nil {
		return fmt.Errorf("清除選項群組失敗：%w", err)
	}
	for i, g := range groups {
		groupID, err := keepKnown(knownGroups, g.Id)
		if err != nil {
			return err
		}
		if err := q.CreateOptionGroup(ctx, dbgen.CreateOptionGroupParams{
			ID: groupID, BrandID: brandID, MenuItemID: itemID, Name: g.Name,
			MinSelect: int32(g.MinSelect), MaxSelect: int32(g.MaxSelect), Position: int32(i),
		}); err != nil {
			return fmt.Errorf("儲存選項群組失敗：%w", err)
		}
		for j, o := range g.Options {
			optionID, err := keepKnown(knownOptions, o.Id)
			if err != nil {
				return err
			}
			if err := q.CreateOption(ctx, dbgen.CreateOptionParams{
				ID: optionID, BrandID: brandID, OptionGroupID: groupID, Name: o.Name,
				PriceDelta: int32(o.PriceDelta), Position: int32(j),
			}); err != nil {
				return fmt.Errorf("儲存選項失敗：%w", err)
			}
		}
	}
	return nil
}

func categoryError(err error) error {
	if database.ViolatesForeignKey(err, "menu_items_category_fkey") {
		return apierr.Invalid("unknown_category", "category does not exist")
	}
	return err
}

// mustAffect 把「沒有影響任何一筆」轉成 404。
func mustAffect(n int64, err error, notFound string) error {
	if err != nil {
		return err
	}
	if n == 0 {
		return apierr.NotFound(notFound)
	}
	return nil
}
