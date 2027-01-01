-- 斷網時先用紙本記帳，恢復後才補登，帳單要算在真正收錢的那一天。

-- +goose Up

-- 補登時店員填的實際收款時間，sold_at 會跟著它；不是補登的是 NULL。
-- paid_at 仍然是在系統上結帳的時間：清點現金看的是它，
-- 補登的現金才會算進下一次清點，不會落在已經清點過的時段而漏掉。
ALTER TABLE bills ADD COLUMN received_at timestamptz;

-- +goose Down

ALTER TABLE bills DROP COLUMN received_at;
