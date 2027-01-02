-- 自訂付款方式：街口、轉帳、禮券等。只留下紀錄，系統不會扣款，和信用卡相同。

-- +goose Up

ALTER TYPE payment_method ADD VALUE 'other';

-- 店長事先設定、店員結帳時選用。刪除只是不能再選，不影響以前的帳單。
CREATE TABLE custom_payment_methods (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id    uuid        NOT NULL REFERENCES brands (id),
    location_id uuid        NOT NULL,
    name        text        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    removed_at  timestamptz,

    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    CONSTRAINT custom_payment_methods_name_not_blank CHECK (btrim(name) <> '')
);
CREATE UNIQUE INDEX custom_payment_methods_live_name ON custom_payment_methods (brand_id, location_id, name) WHERE removed_at IS NULL;

ALTER TABLE custom_payment_methods ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON custom_payment_methods TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE (removed_at) ON custom_payment_methods TO takotable_app;

-- 帳單複製當時的名稱，不參照 custom_payment_methods。
-- 轉成 text 再比較：同一個交易裡剛加的 enum 值還不能直接使用。
ALTER TABLE bills
    ADD COLUMN method_name text,
    ADD CONSTRAINT bills_method_name CHECK ((method::text = 'other') = (method_name IS NOT NULL));

-- +goose Down

-- enum 的值不能單獨移除，要換一個新的型別。已經有自訂付款方式的帳單時會失敗，不會默默改掉付款方式。
ALTER TABLE bills DROP CONSTRAINT bills_method_name;
-- 這兩個索引的條件用到舊的型別，要先移除，換好再建回來（00023_cash_counts.sql）。
DROP INDEX bills_cash_paid, bills_cash_voided;
ALTER TYPE payment_method RENAME TO payment_method_old;
CREATE TYPE payment_method AS ENUM ('cash', 'line_pay', 'card');
ALTER TABLE bills ALTER COLUMN method TYPE payment_method USING method::text::payment_method;
DROP TYPE payment_method_old;
CREATE INDEX bills_cash_paid ON bills (brand_id, location_id, paid_at) WHERE method = 'cash';
CREATE INDEX bills_cash_voided ON bills (brand_id, location_id, voided_at) WHERE method = 'cash' AND voided_at IS NOT NULL;
ALTER TABLE bills DROP COLUMN method_name;
DROP TABLE custom_payment_methods;
