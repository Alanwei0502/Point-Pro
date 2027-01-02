-- 離線收銀補傳上來的紀錄（S19-2，ADR-0009）。

-- +goose Up

CREATE TYPE offline_record_kind AS ENUM ('seat', 'order', 'cancel', 'pay', 'close');

-- 對不上的原因。already_paid：已經付過了。amount_differs：和應付金額不同。
-- table_taken：桌子已經有別人。visit_ended：那一組已經離席。
CREATE TYPE offline_issue AS ENUM ('already_paid', 'amount_differs', 'table_taken', 'visit_ended');

-- id 由裝置產生，也是成立的來客、訂單或帳單的 id，重送時靠它認出來。
-- 不存餐點、備註與取餐稱呼：成立的訂單上都有，而且那裡到期會清除。
CREATE TABLE offline_records (
    id          uuid                PRIMARY KEY,
    brand_id    uuid                NOT NULL REFERENCES brands (id),
    location_id uuid                NOT NULL,
    kind        offline_record_kind NOT NULL,
    -- 哪一組來客或哪一張外帶。
    visit_id    uuid,
    order_id    uuid,
    -- 離線時選的名字，沒有驗證過 PIN。
    operator    text                NOT NULL,
    -- 在店裡發生的時間，已經用上傳當下的時間差修正過平板的時鐘。
    happened_at timestamptz         NOT NULL,
    created_at  timestamptz         NOT NULL DEFAULT now(),
    -- 收了多少錢，只有 pay 有。
    total       integer,
    issue       offline_issue,
    -- 有 issue 時，系統算的應付金額；想坐但坐不了的桌子。
    due         integer,
    tables      text[]              NOT NULL DEFAULT '{}',

    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    FOREIGN KEY (brand_id, visit_id) REFERENCES visits (brand_id, id),
    FOREIGN KEY (brand_id, order_id) REFERENCES orders (brand_id, id),
    CONSTRAINT offline_records_one_subject CHECK (num_nonnulls(visit_id, order_id) = 1),
    CONSTRAINT offline_records_total CHECK ((kind = 'pay') = (total IS NOT NULL))
);

CREATE INDEX offline_records_by_location ON offline_records (brand_id, location_id, happened_at);

ALTER TABLE offline_records ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON offline_records TO takotable_app
    USING (brand_id = current_brand_id());
-- 只能新增與讀取：收過的錢改不掉，也刪不掉。
GRANT SELECT, INSERT ON offline_records TO takotable_app;

-- +goose Down

DROP TABLE offline_records;
DROP TYPE offline_issue;
DROP TYPE offline_record_kind;
