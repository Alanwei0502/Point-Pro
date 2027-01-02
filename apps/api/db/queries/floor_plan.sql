-- name: SetFloorSize :exec
UPDATE locations SET floor_columns = @floor_columns, floor_rows = @floor_rows, updated_at = now() WHERE id = @id;

-- name: ClearTableNames :exec
-- 先換成不會重複的名稱，兩張桌子才能在同一次儲存裡互換桌號：唯一索引每改一列就檢查一次。
UPDATE dining_tables SET name = id::text WHERE location_id = @location_id AND archived_at IS NULL;

-- name: UpdateTable :execrows
UPDATE dining_tables
SET name = @name, capacity = @capacity, shape = @shape, online_bookable = @online_bookable,
    plan_x = @x::integer, plan_y = @y::integer, plan_width = @width::integer, plan_height = @height::integer, updated_at = now()
WHERE id = @id AND location_id = @location_id AND archived_at IS NULL;

-- name: CreateTable :exec
INSERT INTO dining_tables (id, brand_id, location_id, name, capacity, shape, online_bookable, plan_x, plan_y, plan_width, plan_height)
VALUES (@id, @brand_id, @location_id, @name, @capacity, @shape, @online_bookable, @x::integer, @y::integer, @width::integer, @height::integer);

-- name: ArchiveTable :exec
UPDATE dining_tables SET archived_at = now(), updated_at = now()
WHERE id = @id AND location_id = @location_id AND archived_at IS NULL;

-- name: ListFloorFixtures :many
SELECT label, x, y, width, height FROM floor_fixtures WHERE location_id = @location_id ORDER BY id;

-- name: ClearFloorFixtures :exec
DELETE FROM floor_fixtures WHERE location_id = @location_id;

-- name: CreateFloorFixture :exec
INSERT INTO floor_fixtures (brand_id, location_id, label, x, y, width, height)
VALUES (@brand_id, @location_id, @label, @x, @y, @width, @height);
