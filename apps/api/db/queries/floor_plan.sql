-- name: SetFloorSize :exec
UPDATE locations SET floor_columns = @floor_columns, floor_rows = @floor_rows, updated_at = now() WHERE id = @id;

-- name: ClearTablePlacements :exec
UPDATE dining_tables SET plan_x = NULL, plan_y = NULL, plan_width = NULL, plan_height = NULL, updated_at = now()
WHERE location_id = @location_id AND plan_x IS NOT NULL;

-- name: PlaceTable :exec
UPDATE dining_tables
SET shape = @shape, plan_x = @x::integer, plan_y = @y::integer, plan_width = @width::integer, plan_height = @height::integer,
    updated_at = now()
WHERE id = @id AND location_id = @location_id AND archived_at IS NULL;

-- name: ListFloorFixtures :many
SELECT label, x, y, width, height FROM floor_fixtures WHERE location_id = @location_id ORDER BY id;

-- name: ClearFloorFixtures :exec
DELETE FROM floor_fixtures WHERE location_id = @location_id;

-- name: CreateFloorFixture :exec
INSERT INTO floor_fixtures (brand_id, location_id, label, x, y, width, height)
VALUES (@brand_id, @location_id, @label, @x, @y, @width, @height);
