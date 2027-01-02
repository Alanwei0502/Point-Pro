-- 套餐：由幾個分組組成的餐點，例如「主餐選一、飲料選一」。

-- +goose Up

-- 有分組的 menu_items 就是套餐。
CREATE TABLE set_groups (
    id           uuid    PRIMARY KEY,
    brand_id     uuid    NOT NULL REFERENCES brands (id),
    menu_item_id uuid    NOT NULL,
    name         text    NOT NULL,
    -- 要選幾個，剛好這麼多。同一道可以重複選。
    pick_count   integer NOT NULL,
    position     integer NOT NULL,

    UNIQUE (brand_id, id),
    FOREIGN KEY (brand_id, menu_item_id) REFERENCES menu_items (brand_id, id) ON DELETE CASCADE,
    CONSTRAINT set_groups_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT set_groups_pick_count CHECK (pick_count BETWEEN 1 AND 10)
);
CREATE INDEX set_groups_by_item ON set_groups (brand_id, menu_item_id);

ALTER TABLE set_groups ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON set_groups TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE, DELETE ON set_groups TO takotable_app;

-- 分組裡可以選的餐點，以及選它要加多少錢。
CREATE TABLE set_choices (
    id           uuid    PRIMARY KEY,
    brand_id     uuid    NOT NULL REFERENCES brands (id),
    set_group_id uuid    NOT NULL,
    menu_item_id uuid    NOT NULL,
    price_delta  integer NOT NULL,
    position     integer NOT NULL,

    UNIQUE (brand_id, set_group_id, menu_item_id),
    FOREIGN KEY (brand_id, set_group_id) REFERENCES set_groups (brand_id, id) ON DELETE CASCADE,
    -- 還在套餐裡的餐點不能刪除，否則套餐會默默少一個選擇。
    CONSTRAINT set_choices_item_fkey FOREIGN KEY (brand_id, menu_item_id) REFERENCES menu_items (brand_id, id),
    CONSTRAINT set_choices_price_delta CHECK (price_delta BETWEEN 0 AND 1000000)
);
CREATE INDEX set_choices_by_item ON set_choices (brand_id, menu_item_id);

ALTER TABLE set_choices ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON set_choices TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE, DELETE ON set_choices TO takotable_app;

-- 套餐在訂單裡是一列（is_set，金額都算在這裡），裡面的每一道各是一列（set_item_id 指向套餐，單價是 0）。
-- 每一道自己上菜；套餐的 served_quantity 是已經整份上完的份數，也就是每一道的最小值。
ALTER TABLE order_items
    ADD COLUMN is_set boolean NOT NULL DEFAULT false,
    ADD COLUMN set_item_id uuid REFERENCES order_items (id),
    ADD CONSTRAINT order_items_set_part CHECK (set_item_id IS NULL OR (NOT is_set AND unit_price = 0));
CREATE INDEX order_items_by_set ON order_items (set_item_id) WHERE set_item_id IS NOT NULL;

-- +goose Down

ALTER TABLE order_items DROP COLUMN set_item_id, DROP COLUMN is_set;
DROP TABLE set_choices;
DROP TABLE set_groups;
