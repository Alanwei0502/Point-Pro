-- 桌位改成在座位圖上新增與移除，所以使用中的桌位一定有位置。

-- +goose Up

-- 替還沒擺放的桌位找空位：由上到下、由左到右第一個放得下 2×2 的地方；都滿了就把場地往下加兩列。
-- +goose StatementBegin
DO $$
DECLARE
    t    record;
    size record;
    spot record;
BEGIN
    FOR t IN SELECT id, location_id FROM dining_tables WHERE archived_at IS NULL AND plan_x IS NULL ORDER BY location_id, name LOOP
        SELECT floor_columns, floor_rows INTO size FROM locations WHERE id = t.location_id;
        SELECT x, y INTO spot
        FROM generate_series(0, size.floor_rows - 2) AS y, generate_series(0, size.floor_columns - 2) AS x
        WHERE NOT EXISTS (
            SELECT 1 FROM (
                SELECT plan_x, plan_y, plan_width, plan_height FROM dining_tables
                WHERE location_id = t.location_id AND archived_at IS NULL AND plan_x IS NOT NULL
                UNION ALL
                SELECT f.x, f.y, f.width, f.height FROM floor_fixtures f WHERE f.location_id = t.location_id
            ) AS taken (left_x, top_y, width, height)
            WHERE x < taken.left_x + taken.width AND taken.left_x < x + 2
              AND y < taken.top_y + taken.height AND taken.top_y < y + 2
        )
        ORDER BY y, x LIMIT 1;
        IF NOT FOUND THEN
            UPDATE locations SET floor_rows = LEAST(floor_rows + 2, 48) WHERE id = t.location_id RETURNING 0 AS x, floor_rows - 2 AS y INTO spot;
        END IF;
        UPDATE dining_tables SET plan_x = spot.x, plan_y = spot.y, plan_width = 2, plan_height = 2 WHERE id = t.id;
    END LOOP;
END
$$;
-- +goose StatementEnd

ALTER TABLE dining_tables
    ADD CONSTRAINT dining_tables_placed CHECK (archived_at IS NOT NULL OR plan_x IS NOT NULL);

-- +goose Down

ALTER TABLE dining_tables DROP CONSTRAINT dining_tables_placed;
