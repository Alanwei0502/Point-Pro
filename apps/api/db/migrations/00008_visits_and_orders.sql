-- 來客、點餐與訂單（切片 4、5）。來客和訂位是兩個獨立的概念，見 ADR-0006。

-- +goose Up

-- 取餐與出餐時喊的號碼，每家門市 1–999 循環。
ALTER TABLE locations ADD COLUMN last_order_number integer NOT NULL DEFAULT 0;

CREATE TABLE visits (
    id             uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id       uuid        NOT NULL REFERENCES brands (id),
    location_id    uuid        NOT NULL,
    -- 由訂位轉成的來客才有；現場客是 NULL。
    reservation_id uuid,
    party_size     integer     NOT NULL,
    seated_at      timestamptz NOT NULL DEFAULT now(),
    left_at        timestamptz,

    UNIQUE (brand_id, id),
    -- 一筆訂位只能入座一次。
    UNIQUE (brand_id, reservation_id),
    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    FOREIGN KEY (brand_id, reservation_id) REFERENCES reservations (brand_id, id),
    CONSTRAINT visits_party_size CHECK (party_size BETWEEN 1 AND 50)
);

-- 門市畫面只看還在用餐的來客，歷史資料不進這個索引。
CREATE INDEX visits_active ON visits (brand_id, location_id) WHERE left_at IS NULL;

ALTER TABLE visits ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON visits TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE ON visits TO takotable_app;

-- 點餐 QR code 的 token。只存雜湊值就無法重新顯示同一個 QR code，
-- 所以每次顯示都產生一個新的，之前掃過的手機不受影響。離席後全部失效。
CREATE TABLE visit_tokens (
    token_hash bytea       PRIMARY KEY,
    brand_id   uuid        NOT NULL REFERENCES brands (id),
    visit_id   uuid        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),

    FOREIGN KEY (brand_id, visit_id) REFERENCES visits (brand_id, id)
);

CREATE INDEX visit_tokens_by_visit ON visit_tokens (brand_id, visit_id);

ALTER TABLE visit_tokens ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON visit_tokens TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT ON visit_tokens TO takotable_app;

-- 桌位的佔用改成由訂位或來客其中一個持有。
ALTER TABLE table_holds
    ALTER COLUMN reservation_id DROP NOT NULL,
    ADD COLUMN visit_id uuid,
    ADD FOREIGN KEY (brand_id, visit_id) REFERENCES visits (brand_id, id),
    ADD CONSTRAINT table_holds_one_owner CHECK (num_nonnulls(reservation_id, visit_id) = 1);

CREATE INDEX table_holds_by_visit ON table_holds (brand_id, visit_id);

-- ---- 訂單 ----

CREATE TABLE orders (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id      uuid        NOT NULL REFERENCES brands (id),
    location_id   uuid        NOT NULL,
    number        integer     NOT NULL,
    -- 內用屬於來客；外帶沒有來客，改記取餐稱呼。
    visit_id      uuid,
    customer_name text,
    -- 建立訂單的成員當時的名稱；顧客自己點的是 NULL。
    placed_by     text,
    -- 前端每次送出訂單產生一個；網路不穩重送時，用它認出是同一張。
    request_id    uuid        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),

    UNIQUE (brand_id, id),
    UNIQUE (brand_id, request_id),
    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    FOREIGN KEY (brand_id, visit_id) REFERENCES visits (brand_id, id),
    CONSTRAINT orders_dine_in_or_takeout CHECK (num_nonnulls(visit_id, customer_name) = 1)
);

CREATE INDEX orders_by_location ON orders (brand_id, location_id, id);
CREATE INDEX orders_by_visit ON orders (brand_id, visit_id);

ALTER TABLE orders ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON orders TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT ON orders TO takotable_app;

CREATE TABLE order_items (
    id                 uuid    PRIMARY KEY DEFAULT uuidv7(),
    brand_id           uuid    NOT NULL REFERENCES brands (id),
    order_id           uuid    NOT NULL,
    -- 不設外鍵：餐點可以刪除，訂單要留著。只用來統計，顯示一律用下面的快照。
    menu_item_id       uuid    NOT NULL,
    -- 下單當時的品名、選項與單價（已含選項加價）。之後改菜單不影響已經成立的訂單。
    name               text    NOT NULL,
    options            jsonb   NOT NULL,
    unit_price         integer NOT NULL,
    note               text    NOT NULL DEFAULT '',
    quantity           integer NOT NULL,
    served_quantity    integer NOT NULL DEFAULT 0,
    cancelled_quantity integer NOT NULL DEFAULT 0,
    -- 樂觀鎖：每次修改加 1。修改時帶著看到的版本，不符合就代表別人先改過了。
    version            integer NOT NULL DEFAULT 1,

    FOREIGN KEY (brand_id, order_id) REFERENCES orders (brand_id, id),
    CONSTRAINT order_items_unit_price CHECK (unit_price >= 0),
    CONSTRAINT order_items_quantity CHECK (quantity BETWEEN 1 AND 99),
    -- 已經上菜的不能取消，取消的也不能上菜。
    CONSTRAINT order_items_progress CHECK (
        served_quantity >= 0 AND cancelled_quantity >= 0 AND served_quantity + cancelled_quantity <= quantity)
);

CREATE INDEX order_items_by_order ON order_items (brand_id, order_id);
-- 出餐畫面用：只看還沒上完的。
CREATE INDEX order_items_pending ON order_items (brand_id, order_id)
    WHERE served_quantity + cancelled_quantity < quantity;

ALTER TABLE order_items ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON order_items TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE ON order_items TO takotable_app;

-- +goose Down

DROP TABLE order_items;
DROP TABLE orders;
DELETE FROM table_holds WHERE visit_id IS NOT NULL;
ALTER TABLE table_holds
    DROP COLUMN visit_id,
    ALTER COLUMN reservation_id SET NOT NULL;
DROP TABLE visit_tokens;
DROP TABLE visits;
ALTER TABLE locations DROP COLUMN last_order_number;
