-- 離線收銀機：斷網時可以點餐與收現金的那一台門市裝置（ADR-0009）。

-- +goose Up

ALTER TABLE devices ADD COLUMN offline_register boolean NOT NULL DEFAULT false;
-- 兩台各自收錢會重複收同一桌，所以一家門市最多一台。
CREATE UNIQUE INDEX devices_offline_register ON devices (brand_id, location_id) WHERE offline_register;

-- +goose Down

DROP INDEX devices_offline_register;
ALTER TABLE devices DROP COLUMN offline_register;
