-- 依顧客的要求查詢與刪除個資。

-- +goose Up

-- 和 reservations.guest_phone_key 相同的做法（見 00018）：只比對數字的最後九碼，清除之後是空字串。
ALTER TABLE online_takeouts
    ADD COLUMN phone_key text NOT NULL
        GENERATED ALWAYS AS (right(regexp_replace(phone, '[^0-9]', '', 'g'), 9)) STORED;
CREATE INDEX online_takeouts_by_phone ON online_takeouts (brand_id, phone_key) WHERE phone_key <> '';

GRANT UPDATE (name, phone, request) ON online_takeouts TO takotable_app;
GRANT UPDATE (customer_name) ON orders TO takotable_app;

-- +goose Down

REVOKE UPDATE (customer_name) ON orders FROM takotable_app;
REVOKE UPDATE (name, phone, request) ON online_takeouts FROM takotable_app;
DROP INDEX online_takeouts_by_phone;
ALTER TABLE online_takeouts DROP COLUMN phone_key;
