-- 線上外帶的門市設定。取餐時間由營業時間推導出來，不存進資料庫。

-- +goose Up

ALTER TABLE locations
    -- 顧客能不能自己點外帶。一律先付款，所以還要設定 LINE Pay 才會真的開放。
    ADD COLUMN takeout_enabled      boolean NOT NULL DEFAULT false,
    -- 送出後最快幾分鐘可以取餐。
    ADD COLUMN takeout_lead_minutes integer NOT NULL DEFAULT 30,
    -- 每一個取餐時間最多幾張單。
    ADD COLUMN takeout_per_time     integer NOT NULL DEFAULT 5,
    ADD CONSTRAINT locations_takeout_lead_minutes CHECK (takeout_lead_minutes BETWEEN 5 AND 180),
    ADD CONSTRAINT locations_takeout_per_time CHECK (takeout_per_time BETWEEN 1 AND 99);

-- +goose Down

ALTER TABLE locations
    DROP COLUMN takeout_enabled,
    DROP COLUMN takeout_lead_minutes,
    DROP COLUMN takeout_per_time;
