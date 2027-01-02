-- 客人用手機呼叫店員：需要服務，或要結帳。只是通知，不影響訂單與帳單。

-- +goose Up

CREATE TYPE staff_call_kind AS ENUM ('help', 'checkout');

-- answered_at 有值代表已經處理；結帳與離席時也會一起填上。
CREATE TABLE staff_calls (
    id          uuid            PRIMARY KEY DEFAULT uuidv7(),
    brand_id    uuid            NOT NULL REFERENCES brands (id),
    visit_id    uuid            NOT NULL,
    kind        staff_call_kind NOT NULL,
    called_at   timestamptz     NOT NULL DEFAULT now(),
    answered_at timestamptz,

    FOREIGN KEY (brand_id, visit_id) REFERENCES visits (brand_id, id)
);
-- 同一桌同一種，還沒處理的只有一筆。
CREATE UNIQUE INDEX staff_calls_waiting ON staff_calls (brand_id, visit_id, kind) WHERE answered_at IS NULL;

ALTER TABLE staff_calls ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON staff_calls TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE (answered_at) ON staff_calls TO takotable_app;

-- 有些店不希望客人用手機叫人，可以關掉。
ALTER TABLE locations ADD COLUMN staff_calls_enabled boolean NOT NULL DEFAULT true;

-- +goose Down

ALTER TABLE locations DROP COLUMN staff_calls_enabled;
DROP TABLE staff_calls;
DROP TYPE staff_call_kind;
