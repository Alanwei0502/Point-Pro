-- 菜單（切片 2）：分類 → 餐點 → 選項群組 → 選項，以及各門市的供應狀態。

-- +goose Up

CREATE TABLE menu_categories (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id   uuid        NOT NULL REFERENCES brands (id),
    name       text        NOT NULL,
    position   integer     NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    UNIQUE (brand_id, id),
    CONSTRAINT menu_categories_name_not_blank CHECK (btrim(name) <> '')
);

ALTER TABLE menu_categories ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON menu_categories TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE, DELETE ON menu_categories TO takotable_app;

CREATE TABLE menu_items (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id    uuid        NOT NULL REFERENCES brands (id),
    category_id uuid        NOT NULL,
    name        text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    -- 新台幣，整數元。金額不用浮點數，也不需要小數。
    price       integer     NOT NULL,
    -- S3 的物件名稱，不是完整網址：之後換網域或 CDN 時不用改資料。
    image_key   text,
    position    integer     NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),

    UNIQUE (brand_id, id),
    -- 分類底下還有餐點時不能刪除分類。
    CONSTRAINT menu_items_category_fkey
        FOREIGN KEY (brand_id, category_id) REFERENCES menu_categories (brand_id, id),
    CONSTRAINT menu_items_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT menu_items_price_range CHECK (price BETWEEN 0 AND 1000000)
);

CREATE INDEX menu_items_by_category ON menu_items (brand_id, category_id);

ALTER TABLE menu_items ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON menu_items TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE, DELETE ON menu_items TO takotable_app;

CREATE TABLE option_groups (
    id           uuid    PRIMARY KEY,
    brand_id     uuid    NOT NULL REFERENCES brands (id),
    menu_item_id uuid    NOT NULL,
    name         text    NOT NULL,
    -- 顧客最少、最多要選幾個。最少 1 個就是必選。
    min_select   integer NOT NULL,
    max_select   integer NOT NULL,
    position     integer NOT NULL,

    UNIQUE (brand_id, id),
    FOREIGN KEY (brand_id, menu_item_id) REFERENCES menu_items (brand_id, id) ON DELETE CASCADE,
    CONSTRAINT option_groups_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT option_groups_select_range CHECK (min_select >= 0 AND max_select >= 1 AND min_select <= max_select)
);

CREATE INDEX option_groups_by_item ON option_groups (brand_id, menu_item_id);

ALTER TABLE option_groups ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON option_groups TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, DELETE ON option_groups TO takotable_app;

CREATE TABLE options (
    id              uuid    PRIMARY KEY,
    brand_id        uuid    NOT NULL REFERENCES brands (id),
    option_group_id uuid    NOT NULL,
    name            text    NOT NULL,
    price_delta     integer NOT NULL,
    position        integer NOT NULL,

    FOREIGN KEY (brand_id, option_group_id) REFERENCES option_groups (brand_id, id) ON DELETE CASCADE,
    CONSTRAINT options_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT options_price_delta_range CHECK (price_delta BETWEEN 0 AND 1000000)
);

CREATE INDEX options_by_group ON options (brand_id, option_group_id);

ALTER TABLE options ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON options TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, DELETE ON options TO takotable_app;

CREATE TYPE item_availability AS ENUM ('available', 'sold_out', 'hidden');

-- 沒有資料就是供應中，新增餐點或門市時不用先建立一堆預設值。
CREATE TABLE location_menu_items (
    brand_id     uuid              NOT NULL REFERENCES brands (id),
    location_id  uuid              NOT NULL,
    menu_item_id uuid              NOT NULL,
    availability item_availability NOT NULL,
    updated_at   timestamptz       NOT NULL DEFAULT now(),

    PRIMARY KEY (brand_id, location_id, menu_item_id),
    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    FOREIGN KEY (brand_id, menu_item_id) REFERENCES menu_items (brand_id, id) ON DELETE CASCADE
);

CREATE INDEX location_menu_items_by_item ON location_menu_items (brand_id, menu_item_id);

ALTER TABLE location_menu_items ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON location_menu_items TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE, DELETE ON location_menu_items TO takotable_app;

-- 顧客頁面沒有登入，只知道網址上的品牌代稱，要先查出是哪個品牌才能設定 RLS。
-- 和 my_memberships 一樣是擁有者權限的 view；只放本來就公開在網址與頁面上的欄位。
CREATE VIEW public_brands AS SELECT id, slug, name FROM brands;

GRANT SELECT ON public_brands TO takotable_app;

-- +goose Down

DROP VIEW public_brands;
DROP TABLE location_menu_items;
DROP TYPE item_availability;
DROP TABLE options;
DROP TABLE option_groups;
DROP TABLE menu_items;
DROP TABLE menu_categories;
