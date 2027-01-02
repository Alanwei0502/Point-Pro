-- 折扣。

-- +goose Up

-- 店長事先設定、店員結帳時選用的折扣。刪除只是不能再選，不影響已經套用的。
CREATE TABLE discounts (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id    uuid        NOT NULL REFERENCES brands (id),
    location_id uuid        NOT NULL,
    name        text        NOT NULL,
    -- 打掉百分之幾，或折多少元，剛好一個。
    percent     integer,
    amount      integer,
    created_at  timestamptz NOT NULL DEFAULT now(),
    removed_at  timestamptz,

    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    CONSTRAINT discounts_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT discounts_one_kind CHECK (num_nonnulls(percent, amount) = 1),
    CONSTRAINT discounts_percent CHECK (percent BETWEEN 1 AND 99),
    CONSTRAINT discounts_amount CHECK (amount > 0)
);
CREATE INDEX discounts_by_location ON discounts (brand_id, location_id) WHERE removed_at IS NULL;

ALTER TABLE discounts ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON discounts TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE (removed_at) ON discounts TO takotable_app;

-- 套用時複製內容，不參照 discounts：之後刪除或另外新增，已經套用的客人都不變。
-- 內用記在來客，外帶記在訂單。
ALTER TABLE visits
    ADD COLUMN discount_name text,
    ADD COLUMN discount_percent integer,
    ADD COLUMN discount_amount integer,
    ADD CONSTRAINT visits_discount CHECK (num_nonnulls(discount_percent, discount_amount) = num_nonnulls(discount_name));
ALTER TABLE orders
    ADD COLUMN discount_name text,
    ADD COLUMN discount_percent integer,
    ADD COLUMN discount_amount integer,
    ADD CONSTRAINT orders_discount CHECK (
        num_nonnulls(discount_percent, discount_amount) = num_nonnulls(discount_name)
        AND (discount_name IS NULL OR visit_id IS NULL));
GRANT UPDATE (discount_name, discount_percent, discount_amount) ON orders TO takotable_app;

-- 折到 0 元也要有帳單，才查得到折了多少；沒有折扣的帳單仍然要大於 0。
ALTER TABLE bills
    ADD COLUMN discount_name text,
    ADD COLUMN discount integer NOT NULL DEFAULT 0,
    ADD CONSTRAINT bills_discount CHECK (discount >= 0 AND (discount = 0 OR discount_name IS NOT NULL)),
    DROP CONSTRAINT bills_total,
    ADD CONSTRAINT bills_total CHECK (total > 0 OR (total = 0 AND discount > 0)),
    DROP CONSTRAINT bills_service_charge,
    ADD CONSTRAINT bills_service_charge CHECK (service_charge BETWEEN 0 AND total);

-- +goose Down

-- 已經有折到 0 元的帳單時會失敗，不會默默刪掉。
ALTER TABLE bills
    DROP CONSTRAINT bills_service_charge,
    DROP CONSTRAINT bills_total,
    DROP COLUMN discount,
    DROP COLUMN discount_name,
    ADD CONSTRAINT bills_total CHECK (total > 0),
    ADD CONSTRAINT bills_service_charge CHECK (service_charge >= 0 AND service_charge < total);
ALTER TABLE orders DROP COLUMN discount_name, DROP COLUMN discount_percent, DROP COLUMN discount_amount;
ALTER TABLE visits DROP COLUMN discount_name, DROP COLUMN discount_percent, DROP COLUMN discount_amount;
DROP TABLE discounts;
