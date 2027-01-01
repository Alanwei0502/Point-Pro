-- name: CreateBrand :exec
INSERT INTO brands (id, slug, name) VALUES (@id, @slug, @name);

-- name: CreateLocation :one
INSERT INTO locations (brand_id, slug, name) VALUES (@brand_id, @slug, @name)
RETURNING *;

-- name: RenameLocation :one
UPDATE locations SET name = @name, updated_at = now() WHERE id = @id
RETURNING *;

-- name: ListLocations :many
SELECT * FROM locations ORDER BY name, id;

-- name: ListAssignedLocations :many
-- 某個成員被指派的門市。
SELECT l.*
FROM locations l
JOIN member_locations ml ON ml.brand_id = l.brand_id AND ml.location_id = l.id
WHERE ml.member_id = @member_id
ORDER BY l.name, l.id;

-- name: CreateMember :one
INSERT INTO members (brand_id, cognito_sub, role, display_name)
VALUES (@brand_id, @cognito_sub, @role, @display_name)
RETURNING *;

-- name: GetLocationBySlug :one
SELECT * FROM locations WHERE slug = @slug;

-- name: ListPlatformBrands :many
-- 所有品牌，新的在前。要在 database.AsPlatformAdmin 裡執行。
SELECT slug, name, created_at, suspended_at, location_count::integer AS location_count
FROM platform_brands ORDER BY id DESC;

-- name: SetBrandSuspended :one
SELECT set_brand_suspended(@slug, @suspend)::boolean AS found;

-- name: GetSetup :one
-- 開始營業需要的東西是不是都有了。由目前的資料算出來，拿掉最後一張桌子時會再變成沒有。
SELECT
    EXISTS (SELECT 1 FROM menu_items i WHERE i.brand_id = l.brand_id) AS has_menu,
    EXISTS (
        SELECT 1 FROM menu_items i WHERE i.brand_id = l.brand_id AND NOT EXISTS (
            SELECT 1 FROM location_menu_items a
            WHERE a.brand_id = l.brand_id AND a.location_id = l.id AND a.menu_item_id = i.id AND a.availability <> 'available'
        )
    ) AS has_available_item,
    EXISTS (SELECT 1 FROM dining_tables t WHERE t.brand_id = l.brand_id AND t.location_id = l.id AND t.archived_at IS NULL) AS has_table,
    EXISTS (SELECT 1 FROM opening_hours o WHERE o.brand_id = l.brand_id AND o.location_id = l.id) AS has_hours,
    -- 管理者可以操作每一家門市，其他人要被指派（LockMemberForPIN 也是這樣判斷）。
    EXISTS (
        SELECT 1 FROM members m WHERE m.brand_id = l.brand_id AND m.pin_hash IS NOT NULL AND (m.role = 'admin' OR EXISTS (
            SELECT 1 FROM member_locations ml WHERE ml.brand_id = m.brand_id AND ml.member_id = m.id AND ml.location_id = l.id
        ))
    ) AS has_pin,
    EXISTS (SELECT 1 FROM devices d WHERE d.brand_id = l.brand_id AND d.location_id = l.id AND d.revoked_at IS NULL) AS has_device
FROM locations l WHERE l.id = @location_id;
