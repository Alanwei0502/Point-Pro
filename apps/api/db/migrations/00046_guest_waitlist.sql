-- 客人掃 QR code 自己候位。

-- +goose Up

-- 店員在客滿時開放，預設關閉。
ALTER TABLE locations ADD COLUMN guest_waitlist_open boolean NOT NULL DEFAULT false;

-- 和 reservations.guest_phone_key 相同的做法（見 00018），用來認出同一支電話已經在候位。
ALTER TABLE waitlist_entries
    ADD COLUMN phone_key text NOT NULL
        GENERATED ALWAYS AS (right(regexp_replace(guest_phone, '[^0-9]', '', 'g'), 9)) STORED;

-- +goose Down

ALTER TABLE waitlist_entries DROP COLUMN phone_key;
ALTER TABLE locations DROP COLUMN guest_waitlist_open;
