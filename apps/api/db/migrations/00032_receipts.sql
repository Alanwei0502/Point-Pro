-- 結帳明細與錢櫃。錢櫃接在印明細的那一台出單機上，由同一個通道打開。

-- +goose Up

-- 結帳明細由哪一台印，錢櫃也接在這一台。NULL 代表沒有設定。
ALTER TABLE locations ADD COLUMN receipt_printer_id uuid;
ALTER TABLE locations ADD FOREIGN KEY (brand_id, receipt_printer_id) REFERENCES printers (brand_id, id);

-- 這件工作要打開錢櫃。單子可以重複印，錢櫃不能重複開，所以只有第一次取走時才開。
ALTER TABLE print_jobs ADD COLUMN opens_drawer boolean NOT NULL DEFAULT false;

-- 只開錢櫃、不印東西的工作沒有 content。
ALTER TABLE print_jobs DROP CONSTRAINT print_jobs_check1;
ALTER TABLE print_jobs ADD CONSTRAINT print_jobs_content
    CHECK (CASE WHEN finished_at IS NULL THEN content IS NOT NULL OR opens_drawer ELSE content IS NULL END);

-- +goose Down

DELETE FROM print_jobs WHERE finished_at IS NULL AND content IS NULL;
ALTER TABLE print_jobs DROP CONSTRAINT print_jobs_content;
ALTER TABLE print_jobs ADD CONSTRAINT print_jobs_check1 CHECK ((finished_at IS NULL) = (content IS NOT NULL));
ALTER TABLE print_jobs DROP COLUMN opens_drawer;
ALTER TABLE locations DROP COLUMN receipt_printer_id;
