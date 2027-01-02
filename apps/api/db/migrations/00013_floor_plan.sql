-- 座位圖：把桌位與店內的固定設施擺在格子上。
-- 位置與大小的單位都是「格」，畫面再依螢幕大小換算。

-- +goose Up

ALTER TABLE locations
    ADD COLUMN floor_columns integer NOT NULL DEFAULT 24,
    ADD COLUMN floor_rows    integer NOT NULL DEFAULT 14,
    ADD CONSTRAINT locations_floor_size CHECK (floor_columns BETWEEN 8 AND 48 AND floor_rows BETWEEN 6 AND 48);

CREATE TYPE table_shape AS ENUM ('rectangle', 'round');

ALTER TABLE dining_tables
    ADD COLUMN shape       table_shape NOT NULL DEFAULT 'rectangle',
    -- 還沒擺到座位圖上的桌位，這四欄都是 NULL。
    ADD COLUMN plan_x      integer,
    ADD COLUMN plan_y      integer,
    ADD COLUMN plan_width  integer,
    ADD COLUMN plan_height integer,
    ADD CONSTRAINT dining_tables_plan_complete
        CHECK (num_nonnulls(plan_x, plan_y, plan_width, plan_height) IN (0, 4)),
    ADD CONSTRAINT dining_tables_plan_position
        CHECK (plan_x >= 0 AND plan_y >= 0 AND plan_width > 0 AND plan_height > 0);

-- 櫃檯、門口、廚房、牆這些不能坐的東西。只用來認方向，沒有其他功能。
CREATE TABLE floor_fixtures (
    id          uuid    PRIMARY KEY DEFAULT uuidv7(),
    brand_id    uuid    NOT NULL REFERENCES brands (id),
    location_id uuid    NOT NULL,
    label       text    NOT NULL,
    x           integer NOT NULL,
    y           integer NOT NULL,
    width       integer NOT NULL,
    height      integer NOT NULL,

    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    CONSTRAINT floor_fixtures_label_not_blank CHECK (btrim(label) <> ''),
    CONSTRAINT floor_fixtures_position CHECK (x >= 0 AND y >= 0 AND width > 0 AND height > 0)
);

CREATE INDEX floor_fixtures_by_location ON floor_fixtures (brand_id, location_id);

ALTER TABLE floor_fixtures ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON floor_fixtures TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, DELETE ON floor_fixtures TO takotable_app;

-- +goose Down

DROP TABLE floor_fixtures;
ALTER TABLE dining_tables
    DROP COLUMN shape,
    DROP COLUMN plan_x,
    DROP COLUMN plan_y,
    DROP COLUMN plan_width,
    DROP COLUMN plan_height;
DROP TYPE table_shape;
ALTER TABLE locations
    DROP COLUMN floor_columns,
    DROP COLUMN floor_rows;
