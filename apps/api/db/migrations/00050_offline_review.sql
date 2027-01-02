-- 待確認的離線紀錄由主管授權標示處理好了（S19-4）。誰處理、誰授權在操作紀錄裡。

-- +goose Up

ALTER TABLE offline_records ADD COLUMN resolved_at timestamptz;
-- 收過的錢仍然改不掉，只能標示處理好了。
GRANT UPDATE (resolved_at) ON offline_records TO takotable_app;

-- 每一頁都要看有沒有待確認的。
CREATE INDEX offline_records_unconfirmed ON offline_records (brand_id, location_id, happened_at)
    WHERE issue IS NOT NULL AND resolved_at IS NULL;

-- +goose Down

ALTER TABLE offline_records DROP COLUMN resolved_at;
