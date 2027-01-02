-- 出餐區：廚房單依分類印到不同的出單機，廚房畫面也可以只看一區。

-- +goose Up

-- 出餐區屬於品牌，因為菜單是每家門市共用的。
CREATE TABLE stations (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id   uuid        NOT NULL REFERENCES brands (id),
    name       text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 50),
    created_at timestamptz NOT NULL DEFAULT now(),

    UNIQUE (brand_id, id)
);

-- 沒有指定的分類屬於「其他」。刪除出餐區時，它的分類也回到「其他」。
ALTER TABLE menu_categories ADD COLUMN station_id uuid;
ALTER TABLE menu_categories ADD FOREIGN KEY (brand_id, station_id) REFERENCES stations (brand_id, id) ON DELETE SET NULL (station_id);

-- 下單當時的出餐區，之後把分類搬走，取消單仍然印到正在做的那一區。
-- 和 menu_item_id 一樣不設外鍵；找不到的出餐區當成「其他」。
ALTER TABLE order_items ADD COLUMN station_id uuid;

-- 每家門市的每個出餐區由哪一台印。station_id 是 NULL 代表「其他」；沒有資料就不印。
CREATE TABLE station_printers (
    brand_id    uuid NOT NULL REFERENCES brands (id),
    location_id uuid NOT NULL,
    station_id  uuid,
    printer_id  uuid NOT NULL,

    UNIQUE NULLS NOT DISTINCT (brand_id, location_id, station_id),
    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    FOREIGN KEY (brand_id, station_id) REFERENCES stations (brand_id, id) ON DELETE CASCADE,
    FOREIGN KEY (brand_id, printer_id) REFERENCES printers (brand_id, id)
);

ALTER TABLE stations ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON stations TO takotable_app USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE (name), DELETE ON stations TO takotable_app;

ALTER TABLE station_printers ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON station_printers TO takotable_app USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, DELETE ON station_printers TO takotable_app;

-- +goose Down

DROP TABLE station_printers;
ALTER TABLE order_items DROP COLUMN station_id;
ALTER TABLE menu_categories DROP COLUMN station_id;
DROP TABLE stations;
