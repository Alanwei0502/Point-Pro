-- 認出同一位顧客先前的訂位：來過幾次、有幾次沒到。

-- +goose Up

-- 電話的寫法不固定（0912-345-678、+886912345678），只比對數字的最後九碼。
-- 獨立成一欄而不是在查詢裡計算：RLS 會讓函式索引失效（原因見 migration 00014），單純的文字相等則不會。
-- 個資清除後 guest_phone 是空字串，這一欄會跟著變成空字串。
ALTER TABLE reservations
    ADD COLUMN guest_phone_key text NOT NULL
        GENERATED ALWAYS AS (right(regexp_replace(guest_phone, '[^0-9]', '', 'g'), 9)) STORED;

CREATE INDEX reservations_by_phone ON reservations (brand_id, location_id, guest_phone_key)
    WHERE guest_phone_key <> '';

-- +goose Down

DROP INDEX reservations_by_phone;
ALTER TABLE reservations DROP COLUMN guest_phone_key;
