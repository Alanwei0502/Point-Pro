-- 廚房的畫面沒有開著時提醒櫃台，否則客人點了餐，廚房卻看不到。

-- +goose Up

ALTER TABLE devices
    -- 這台裝置最後一次看著「廚房」的時間。休眠、斷線或停在輸入 PIN 的畫面時不再更新；
    -- 主動換到其他頁面，或店員按「不用再提醒」時清成 NULL。
    ADD COLUMN kitchen_seen_at timestamptz;

-- +goose Down

ALTER TABLE devices DROP COLUMN kitchen_seen_at;
