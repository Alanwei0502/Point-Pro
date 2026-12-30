-- 內用的服務費。

-- +goose Up

-- 整數百分比，0 代表不收。
ALTER TABLE locations
    ADD COLUMN service_charge_percent integer NOT NULL DEFAULT 0,
    ADD CONSTRAINT locations_service_charge CHECK (service_charge_percent BETWEEN 0 AND 20);

-- 入座時從門市複製過來。之後改設定，已經入座的客人與 LINE Pay 正在扣款的金額都不會變。
ALTER TABLE visits
    ADD COLUMN service_charge_percent integer NOT NULL DEFAULT 0,
    ADD CONSTRAINT visits_service_charge CHECK (service_charge_percent BETWEEN 0 AND 20);

-- total 裡面有多少是服務費。
ALTER TABLE bills
    ADD COLUMN service_charge integer NOT NULL DEFAULT 0,
    ADD CONSTRAINT bills_service_charge CHECK (service_charge >= 0 AND service_charge < total);

-- +goose Down

ALTER TABLE bills DROP COLUMN service_charge;
ALTER TABLE visits DROP COLUMN service_charge_percent;
ALTER TABLE locations DROP COLUMN service_charge_percent;
