-- 店裡離線時擋下顧客自己送的訂單，否則客人以為點好了，廚房卻看不到。

-- +goose Up

ALTER TABLE devices
    -- 裝置最後一次回報的時間，從來沒有回報過是 NULL。
    ADD COLUMN reported_at timestamptz,
    -- 最後一次回報時畫面是不是開著。休眠或離開頁面之前會回報 false，所以停在 true 又沒有下一次就是離線。
    ADD COLUMN watching boolean NOT NULL DEFAULT false;

-- +goose Down

ALTER TABLE devices DROP COLUMN watching, DROP COLUMN reported_at;
