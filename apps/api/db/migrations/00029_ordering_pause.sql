-- 廚房忙不過來時，暫停顧客自己送單一段時間。

-- +goose Up

-- 過了這個時間就恢復，不用有人按，也不用排程去清掉。
ALTER TABLE locations ADD COLUMN ordering_paused_until timestamptz;

-- +goose Down

ALTER TABLE locations DROP COLUMN ordering_paused_until;
