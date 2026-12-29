-- 作廢後改天才重新結帳時，金額算在原本那一天。

-- +goose Up

-- 決定帳單算在哪一天的實收。通常和 paid_at 相同；重新結帳時沿用第一張帳單的，
-- 因為作廢是從原本那一天扣掉，補回來也要在同一天，兩天的對帳才不會一多一少。
-- paid_at 仍然是真正收款的時間。
ALTER TABLE bills ADD COLUMN sold_at timestamptz NOT NULL DEFAULT now();
-- 以前的報表已經對過帳，維持原本的日期。
UPDATE bills SET sold_at = paid_at;

DROP INDEX bills_by_day;
CREATE INDEX bills_by_day ON bills (brand_id, location_id, sold_at);

-- 結帳時查詢之前作廢的帳單。作廢很少，只收錄作廢的，歷史帳單再多也不會變慢。
CREATE INDEX bills_voided_by_visit ON bills (brand_id, visit_id) WHERE voided_at IS NOT NULL;
CREATE INDEX bills_voided_by_order ON bills (brand_id, order_id) WHERE voided_at IS NOT NULL;

-- +goose Down

DROP INDEX bills_voided_by_order;
DROP INDEX bills_voided_by_visit;
DROP INDEX bills_by_day;
CREATE INDEX bills_by_day ON bills (brand_id, location_id, paid_at);
ALTER TABLE bills DROP COLUMN sold_at;
