-- 還沒結帳的外帶要一直留在待出餐清單，其他訂單只看最近一天。

-- +goose Up

-- 獨立成一欄而不是每次比對帳單：歷史訂單越多，比對越慢，而出餐畫面每次有變動都會重新查詢。
-- 只由建立訂單、結帳與作廢帳單的 SQL 修改。
ALTER TABLE orders ADD COLUMN unpaid_takeout boolean NOT NULL DEFAULT false;

UPDATE orders o SET unpaid_takeout = true
WHERE o.visit_id IS NULL AND NOT EXISTS (
    SELECT 1 FROM bills b WHERE b.brand_id = o.brand_id AND b.order_id = o.id AND b.voided_at IS NULL
);

CREATE INDEX orders_unpaid_takeout ON orders (brand_id, location_id) WHERE unpaid_takeout;

GRANT UPDATE (unpaid_takeout) ON orders TO takotable_app;

-- +goose Down

REVOKE UPDATE (unpaid_takeout) ON orders FROM takotable_app;
ALTER TABLE orders DROP COLUMN unpaid_takeout;
