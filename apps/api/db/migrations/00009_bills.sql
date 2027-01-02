-- 結帳（切片 6）。

-- +goose Up

CREATE TYPE payment_method AS ENUM ('cash');

-- 帳單在付清的當下成立，所以沒有「未付款」的帳單：還沒結帳就是還沒有帳單。
CREATE TABLE bills (
    id          uuid           PRIMARY KEY DEFAULT uuidv7(),
    brand_id    uuid           NOT NULL REFERENCES brands (id),
    location_id uuid           NOT NULL,
    -- 內用以來客為單位，外帶以訂單為單位。
    visit_id    uuid,
    order_id    uuid,
    total       integer        NOT NULL,
    method      payment_method NOT NULL,
    -- 收款的成員當時的名稱。
    cashier     text           NOT NULL,
    paid_at     timestamptz    NOT NULL DEFAULT now(),
    -- 作廢後保留紀錄，可以重新結帳。誰作廢、誰核准記在操作紀錄。
    voided_at   timestamptz,

    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    FOREIGN KEY (brand_id, visit_id) REFERENCES visits (brand_id, id),
    FOREIGN KEY (brand_id, order_id) REFERENCES orders (brand_id, id),
    CONSTRAINT bills_one_subject CHECK (num_nonnulls(visit_id, order_id) = 1),
    CONSTRAINT bills_total CHECK (total > 0)
);

-- 同一個來客或外帶訂單只能有一張有效的帳單，重複按下結帳也不會收兩次錢。
CREATE UNIQUE INDEX bills_live_by_visit ON bills (brand_id, visit_id) WHERE voided_at IS NULL;
CREATE UNIQUE INDEX bills_live_by_order ON bills (brand_id, order_id) WHERE voided_at IS NULL;
CREATE INDEX bills_by_day ON bills (brand_id, location_id, paid_at);

ALTER TABLE bills ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON bills TO takotable_app
    USING (brand_id = current_brand_id());
-- 帳單成立後只有作廢時間可以改，金額與付款方式在資料庫就改不了。
GRANT SELECT, INSERT, UPDATE (voided_at) ON bills TO takotable_app;

-- 出餐畫面改成只看最近的訂單，索引跟著改用時間。
DROP INDEX orders_by_location;
CREATE INDEX orders_by_location ON orders (brand_id, location_id, created_at);

-- +goose Down

DROP INDEX orders_by_location;
CREATE INDEX orders_by_location ON orders (brand_id, location_id, id);
DROP TABLE bills;
DROP TYPE payment_method;
