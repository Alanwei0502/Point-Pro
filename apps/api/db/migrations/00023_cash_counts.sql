-- 打烊時清點錢櫃的現金。

-- +goose Up

-- 每次清點後留在錢櫃、用來找零的金額。
ALTER TABLE locations
    ADD COLUMN cash_float integer NOT NULL DEFAULT 0,
    ADD CONSTRAINT locations_cash_float CHECK (cash_float BETWEEN 0 AND 100000);

-- 只新增，不修改金額。數錯時再清點一次，舊的填 replaced_at。
CREATE TABLE cash_counts (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id    uuid        NOT NULL REFERENCES brands (id),
    location_id uuid        NOT NULL,
    -- 從什麼時候開始算：上次清點，或第一次清點那天的 00:00。
    since       timestamptz NOT NULL,
    -- 開始時錢櫃裡的錢，與這段時間收的現金（扣掉作廢退還的，可能是負數）。兩個加起來就是應有的金額。
    opening     integer     NOT NULL,
    received    integer     NOT NULL,
    counted     integer     NOT NULL,
    -- 清點後留在錢櫃的錢，是下一次的 opening。
    closing     integer     NOT NULL,
    note        text        NOT NULL DEFAULT '',
    counted_by  text        NOT NULL,
    -- 用 clock_timestamp() 而不是 now()：now() 是交易開始的時間，等門市的鎖時會停在過去。
    -- 清點、結帳與作廢都在拿到鎖之後才記時間，才不會有帳單落在兩次清點之間而沒算到。
    counted_at  timestamptz NOT NULL DEFAULT clock_timestamp(),
    replaced_at timestamptz,

    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    CONSTRAINT cash_counts_counted CHECK (counted >= 0),
    CONSTRAINT cash_counts_closing CHECK (closing BETWEEN 0 AND counted)
);
CREATE INDEX cash_counts_by_location ON cash_counts (brand_id, location_id, counted_at);

ALTER TABLE cash_counts ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON cash_counts TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE (note, replaced_at) ON cash_counts TO takotable_app;

-- 統計一段時間內收與退的現金。
CREATE INDEX bills_cash_paid ON bills (brand_id, location_id, paid_at) WHERE method = 'cash';
CREATE INDEX bills_cash_voided ON bills (brand_id, location_id, voided_at) WHERE method = 'cash' AND voided_at IS NOT NULL;

-- +goose Down

DROP INDEX bills_cash_voided;
DROP INDEX bills_cash_paid;
DROP TABLE cash_counts;
ALTER TABLE locations DROP COLUMN cash_float;
