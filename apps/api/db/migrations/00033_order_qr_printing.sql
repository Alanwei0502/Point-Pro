-- 入座時列印點餐 QR code。

-- +goose Up

-- 點餐 QR code 由哪一台印，NULL 代表沒有設定；入座時要不要自動印。
ALTER TABLE locations ADD COLUMN qr_printer_id uuid;
ALTER TABLE locations ADD COLUMN prints_qr_on_seating boolean NOT NULL DEFAULT false;
ALTER TABLE locations ADD FOREIGN KEY (brand_id, qr_printer_id) REFERENCES printers (brand_id, id);

-- 印的是哪一組客人的點餐 QR code，其他的單子是 NULL。離席後 QR code 失效，還沒印的就不用印了。
ALTER TABLE print_jobs ADD COLUMN visit_id uuid;
ALTER TABLE print_jobs ADD FOREIGN KEY (brand_id, visit_id) REFERENCES visits (brand_id, id);

-- +goose Down

ALTER TABLE print_jobs DROP COLUMN visit_id;
ALTER TABLE locations DROP COLUMN prints_qr_on_seating;
ALTER TABLE locations DROP COLUMN qr_printer_id;
