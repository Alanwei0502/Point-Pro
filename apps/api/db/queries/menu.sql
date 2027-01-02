-- name: ListMenuCategories :many
SELECT * FROM menu_categories ORDER BY position, id;

-- name: ListMenuItems :many
SELECT * FROM menu_items ORDER BY position, id;

-- name: ListOptionGroups :many
SELECT * FROM option_groups ORDER BY position, id;

-- name: ListOptions :many
SELECT * FROM options ORDER BY position, id;

-- name: CreateMenuCategory :one
-- 新的分類排在最後。
INSERT INTO menu_categories (brand_id, name, station_id, position)
VALUES (@brand_id, @name, sqlc.narg(station_id), (SELECT COALESCE(max(position), 0) + 1 FROM menu_categories))
RETURNING id;

-- name: UpdateMenuCategory :execrows
UPDATE menu_categories SET name = @name, station_id = sqlc.narg(station_id), updated_at = now() WHERE id = @id;

-- name: DeleteMenuCategory :execrows
DELETE FROM menu_categories WHERE id = @id;

-- name: OrderMenuCategories :execrows
-- 依陣列的順序重新編號。
UPDATE menu_categories c SET position = o.position, updated_at = now()
FROM unnest(@ids::uuid[]) WITH ORDINALITY AS o(id, position)
WHERE c.id = o.id;

-- name: OrderMenuItems :execrows
UPDATE menu_items i SET position = o.position, updated_at = now()
FROM unnest(@ids::uuid[]) WITH ORDINALITY AS o(id, position)
WHERE i.id = o.id AND i.category_id = @category_id;

-- name: CreateMenuItem :one
INSERT INTO menu_items (brand_id, category_id, name, description, price, image_key, position)
VALUES (@brand_id, @category_id, @name, @description, @price, @image_key,
        (SELECT COALESCE(max(position), 0) + 1 FROM menu_items))
RETURNING id;

-- name: LockMenuItem :one
-- 修改或刪除之前先取得目前的內容，之後才知道哪一張圖片不再使用、價格改了多少。
SELECT * FROM menu_items WHERE id = @id FOR UPDATE;

-- name: ImageInUse :one
-- 多道餐點可以共用同一張圖片。
SELECT EXISTS (SELECT 1 FROM menu_items WHERE image_key = @image_key::text);

-- name: UpdateMenuItem :execrows
UPDATE menu_items
SET category_id = @category_id, name = @name, description = @description, price = @price,
    image_key = @image_key, updated_at = now()
WHERE id = @id;

-- name: DeleteMenuItem :execrows
DELETE FROM menu_items WHERE id = @id;

-- name: ListItemOptionIDs :many
-- 餐點目前的選項群組與選項，儲存時用來判斷哪些 ID 可以沿用、加價有沒有改。
SELECT g.id AS group_id, o.id AS option_id, o.price_delta
FROM option_groups g
JOIN options o ON o.brand_id = g.brand_id AND o.option_group_id = g.id
WHERE g.menu_item_id = @menu_item_id;

-- name: DeleteItemOptionGroups :exec
DELETE FROM option_groups WHERE menu_item_id = @menu_item_id;

-- name: CreateOptionGroup :exec
INSERT INTO option_groups (id, brand_id, menu_item_id, name, min_select, max_select, position)
VALUES (@id, @brand_id, @menu_item_id, @name, @min_select, @max_select, @position);

-- name: CreateOption :exec
INSERT INTO options (id, brand_id, option_group_id, name, price_delta, position)
VALUES (@id, @brand_id, @option_group_id, @name, @price_delta, @position);

-- name: ListOptionGroupPresets :many
SELECT * FROM option_group_presets ORDER BY id;

-- name: CreateOptionGroupPreset :one
INSERT INTO option_group_presets (brand_id, name, min_select, max_select, options)
VALUES (@brand_id, @name, @min_select, @max_select, @options)
RETURNING id;

-- name: UpdateOptionGroupPreset :execrows
UPDATE option_group_presets
SET name = @name, min_select = @min_select, max_select = @max_select, options = @options, updated_at = now()
WHERE id = @id;

-- name: DeleteOptionGroupPreset :execrows
DELETE FROM option_group_presets WHERE id = @id;

-- name: ListAvailability :many
-- 恢復供應時資料還在，只是改成 available，所以要排除。
SELECT menu_item_id, availability FROM location_menu_items WHERE location_id = @location_id AND availability <> 'available';

-- name: SetAvailability :execrows
-- 從 menu_items 選出來再寫入：餐點不存在時影響 0 筆，不會變成外鍵錯誤。
INSERT INTO location_menu_items (brand_id, location_id, menu_item_id, availability)
SELECT i.brand_id, @location_id, i.id, @availability FROM menu_items i WHERE i.id = @menu_item_id
ON CONFLICT (brand_id, location_id, menu_item_id)
DO UPDATE SET availability = EXCLUDED.availability, updated_at = now();

-- name: FindPublicBrand :one
SELECT id, slug, name, suspended FROM public_brands WHERE slug = @slug;

-- name: ListSetGroups :many
SELECT * FROM set_groups ORDER BY position, id;

-- name: ListSetChoices :many
SELECT * FROM set_choices ORDER BY position, id;

-- name: ListItemSetIDs :many
-- 套餐目前的分組與選擇，儲存時用來判斷哪些 ID 可以沿用、加價有沒有改。
SELECT g.id AS group_id, c.id AS choice_id, c.menu_item_id, c.price_delta, i.name
FROM set_groups g
JOIN set_choices c ON c.brand_id = g.brand_id AND c.set_group_id = g.id
JOIN menu_items i ON i.brand_id = c.brand_id AND i.id = c.menu_item_id
WHERE g.menu_item_id = @menu_item_id;

-- name: DeleteItemSetGroups :exec
DELETE FROM set_groups WHERE menu_item_id = @menu_item_id;

-- name: CreateSetGroup :exec
INSERT INTO set_groups (id, brand_id, menu_item_id, name, pick_count, position)
VALUES (@id, @brand_id, @menu_item_id, @name, @pick_count, @position);

-- name: CreateSetChoice :exec
INSERT INTO set_choices (id, brand_id, set_group_id, menu_item_id, price_delta, position)
VALUES (@id, @brand_id, @set_group_id, @menu_item_id, @price_delta, @position);

-- name: HasNestedSet :one
-- 有沒有套餐包含另一個套餐。
SELECT EXISTS (
    SELECT 1 FROM set_choices c JOIN set_groups g ON g.brand_id = c.brand_id AND g.menu_item_id = c.menu_item_id
);

-- name: ListSetsWithItem :many
-- 哪些套餐可以選到這道餐點。
SELECT DISTINCT i.name FROM set_choices c
JOIN set_groups g ON g.brand_id = c.brand_id AND g.id = c.set_group_id
JOIN menu_items i ON i.brand_id = g.brand_id AND i.id = g.menu_item_id
WHERE c.menu_item_id = @menu_item_id
ORDER BY i.name;
