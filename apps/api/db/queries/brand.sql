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
